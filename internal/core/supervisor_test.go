package core_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// crashEngine runs units that stay up until a test crashes them; a unit it starts while crashOnStart is set is gone
// by the next look.
type crashEngine struct {
	processEngine

	mu           sync.Mutex
	up           map[string]bool
	starts       map[string]int
	crashOnStart bool
}

func (e *crashEngine) Start(_ context.Context, u contract.Unit) (contract.Handle, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.up[u.Name] = !e.crashOnStart
	e.starts[u.Name]++

	return contract.Handle{}, nil
}

func (e *crashEngine) Status(_ context.Context, u contract.Unit, _ contract.Handle) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.up[u.Name] {
		return contract.UnitRunning, nil
	}

	return contract.UnitExited, nil
}

func (e *crashEngine) Stop(_ context.Context, u contract.Unit, _ contract.Handle) error {
	e.crash(u.Name)

	return nil
}

func (e *crashEngine) crash(name string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.up[name] = false
}

func (e *crashEngine) startsOf(name string) int {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.starts[name]
}

// supervised returns a core whose workspace shop-a is up with the services of yaml, all process services of one
// repository, on a [crashEngine], and the function that makes its supervisor look once.
func supervised(t *testing.T, services string) (*core.Core, *crashEngine, func(context.Context)) {
	t.Helper()

	engine := &crashEngine{up: map[string]bool{}, starts: map[string]int{}}
	c, tick := supervisedOn(t, engine, services)

	return c, engine, tick
}

// supervisedOn is [supervised] on engine.
func supervisedOn(t *testing.T, engine contract.Engine, services string) (*core.Core, func(context.Context)) {
	t.Helper()

	c := upOn(t, engine, services)

	return c, c.NewSupervisor()
}

// upOn returns a core whose workspace shop-a is up with the services of yaml, all process services of one
// repository, on engine.
func upOn(t *testing.T, engine contract.Engine, services string) *core.Core {
	t.Helper()

	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c := newCore(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
%s`, newRepo(t, t.TempDir(), "booking-service"), services))

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	return c
}

// serviceOf is the state of service name of workspace shop-a.
func serviceOf(t *testing.T, c *core.Core, name string) contract.ServiceState {
	t.Helper()

	ws, err := c.Get(t.Context(), "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	for _, s := range ws.Services {
		if s.Name == name {
			return s
		}
	}

	t.Fatalf("no service %s", name)

	return contract.ServiceState{}
}

// look makes the supervisor look until done holds: its waits are milliseconds in these tests.
func look(t *testing.T, tick func(context.Context), done func() bool) {
	t.Helper()

	for range 400 {
		tick(t.Context())

		if done() {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatal("the supervisor did not get there")
}

// A service that exits starts again when its restart says on-failure, and one that the user stopped stays stopped.
func TestAnExitedServiceStartsAgainButAStoppedOneDoesNot(t *testing.T) {
	t.Parallel()

	c, engine, tick := supervised(t, `
  api: {repo: booking-service, run: process, command: "true", restart: {policy: on-failure, delay: 1ms}}
  jobs: {repo: booking-service, run: process, command: "true", restart: on-failure}
  plain: {repo: booking-service, run: process, command: "true"}
`)

	if _, err := c.Down(t.Context(), "shop-a", []string{"jobs"}, false); err != nil {
		t.Fatal(err)
	}

	engine.crash("api")
	engine.crash("plain")

	look(t, tick, func() bool { return serviceOf(t, c, "api").Status == contract.UnitRunning })

	for range 5 {
		tick(t.Context())
	}

	if got := serviceOf(t, c, "api"); got.Restarts != 1 || engine.startsOf("api") != 2 {
		t.Errorf("api: %d restarts and %d starts, want 1 and 2", got.Restarts, engine.startsOf("api"))
	}

	if got := serviceOf(t, c, "jobs"); got.Status != contract.UnitStopped || engine.startsOf("jobs") != 1 {
		t.Errorf("jobs: %s after %d starts, want stopped after 1", got.Status, engine.startsOf("jobs"))
	}

	if got := serviceOf(t, c, "plain"); got.Status != contract.UnitExited || engine.startsOf("plain") != 1 {
		t.Errorf("plain: %s after %d starts, want exited after 1", got.Status, engine.startsOf("plain"))
	}
}

// A service that exits again each time it starts is started again max times, then failed, and left failed.
func TestAServiceThatKeepsExitingIsFailedAfterMax(t *testing.T) {
	t.Parallel()

	c, engine, tick := supervised(t, `
  api: {repo: booking-service, run: process, command: "true", restart: {policy: on-failure, delay: 1ms, max: 2}}
`)

	var (
		mu    sync.Mutex
		shown []string
	)

	c.SetNotifier(func(_ context.Context, text string) {
		mu.Lock()
		defer mu.Unlock()

		shown = append(shown, text)
	})

	engine.mu.Lock()
	engine.crashOnStart = true
	engine.up["api"] = false
	engine.mu.Unlock()

	look(t, tick, func() bool { return serviceOf(t, c, "api").Status == contract.UnitFailed })

	for range 5 {
		tick(t.Context())
	}

	if got := engine.startsOf("api"); got != 3 {
		t.Errorf("api started %d times, want 1 and 2 restarts", got)
	}

	// The notification comes once, when the service fails, and not again at each look afterwards.
	mu.Lock()
	defer mu.Unlock()

	if len(shown) != 1 || !strings.Contains(shown[0], "shop-a: api failed after 2 restarts") {
		t.Errorf("notifications %q, want one that says shop-a: api failed after 2 restarts", shown)
	}

	events, err := c.Events(t.Context(), -1, 100)
	if err != nil {
		t.Fatal(err)
	}

	for _, ev := range events {
		if ev.Type == contract.EventUnitFailed &&
			strings.Contains(ev.Message, "restarted 2 times in 10m; it keeps exiting") {
			return
		}
	}

	t.Errorf("no unit.failed event says it restarted 2 times: %+v", events)
}

// A service is unhealthy once its check failed retries times in a row and healthy again after one success. One that
// is unhealthy restarts when its health says restart, as often as its restart rules allow, then fails.
func TestHealthFollowsTheCheckAndAnUnhealthyServiceRestarts(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	web := filepath.Join(dir, "web")

	c, engine, tick := supervised(t, fmt.Sprintf(`
  web: {repo: booking-service, run: process, command: "true", health: {check: "test -f %s", every: 1ms, retries: 2}}
  worker:
    repo: booking-service
    run: process
    command: "true"
    restart: {delay: 1ms, max: 1}
    health: {check: "test -f %s/never", every: 1ms, retries: 2, restart: true}
`, web, dir))

	health := func() string { return serviceOf(t, c, "web").Health }

	if err := os.WriteFile(web, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	look(t, tick, func() bool { return health() == contract.HealthHealthy })

	if err := os.Remove(web); err != nil {
		t.Fatal(err)
	}

	look(t, tick, func() bool { return health() == contract.HealthUnhealthy })

	if got := serviceOf(t, c, "web"); got.HealthReason == "" || got.Restarts != 0 || engine.startsOf("web") != 1 {
		t.Errorf("web: reason %q, %d restarts, %d starts, want a reason and no restart", got.HealthReason,
			got.Restarts, engine.startsOf("web"))
	}

	if err := os.WriteFile(web, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	look(t, tick, func() bool { return health() == contract.HealthHealthy })

	look(t, tick, func() bool { return serviceOf(t, c, "worker").Status == contract.UnitFailed })

	if got := engine.startsOf("worker"); got != 2 {
		t.Errorf("worker started %d times, want 1 and one restart", got)
	}
}

// A service of a shared instance starts again as its template says, and the restart is an event of the instance.
func TestAnExitedSharedServiceStartsAgain(t *testing.T) {
	t.Parallel()

	c, engine, tick := supervised(t, `
  db: {repo: booking-service, run: process, command: "true", port: 5432, ready: "true", shared: true, restart: {policy: on-failure, delay: 1ms}}
  api: {repo: booking-service, run: process, command: "true", depends_on: [db]}
`)

	engine.crash("db")

	look(t, tick, func() bool { return serviceOf(t, c, "db").Status == contract.UnitRunning })

	if got := engine.startsOf("db"); got != 2 {
		t.Errorf("db started %d times, want 2", got)
	}

	instances, err := c.SharedList(t.Context())
	if err != nil || len(instances) != 1 || instances[0].Status != contract.StatusUp {
		t.Fatalf("shared instances %+v, %v; want one that is up", instances, err)
	}

	events, err := c.Events(t.Context(), -1, 100)
	if err != nil {
		t.Fatal(err)
	}

	for _, ev := range events {
		if ev.Type == contract.EventUnitRestarted && ev.Unit == "db" && ev.Owner == instances[0].ID {
			return
		}
	}

	t.Errorf("no unit.restarted event of the shared instance %s: %+v", instances[0].ID, events)
}
