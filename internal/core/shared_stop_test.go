package core_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// stopsEngine is a [processEngine] whose units run until it stops them, and that records the units it stops.
type stopsEngine struct {
	processEngine

	mu      sync.Mutex
	up      map[unitKey]bool
	stopped []string
}

// unitKey is what an engine knows a unit by.
type unitKey struct{ owner, name string }

func key(u contract.Unit) unitKey { return unitKey{owner: u.Owner, name: u.Name} }

func (e *stopsEngine) Start(_ context.Context, u contract.Unit) (contract.Handle, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.up[key(u)] = true

	return contract.Handle{}, nil
}

func (e *stopsEngine) Status(_ context.Context, u contract.Unit, _ contract.Handle) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.up[key(u)] {
		return contract.UnitRunning, nil
	}

	return contract.UnitExited, nil
}

func (e *stopsEngine) Stop(_ context.Context, u contract.Unit, _ contract.Handle) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.up[key(u)] = false
	e.stopped = append(e.stopped, u.Name)

	return nil
}

// take returns the names of the units stopped since it last did, sorted.
func (e *stopsEngine) take() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	out := slices.Sorted(slices.Values(e.stopped))
	e.stopped = nil

	return out
}

func (e *stopsEngine) running() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	var out []string

	for u, up := range e.up {
		if up {
			out = append(out, u.name)
		}
	}

	slices.Sort(out)

	return out
}

// sharingShop returns a core whose workspace shop-a is up on a [stopsEngine]: cms needs the shared db through
// depends_on, admin the shared search through a reference, and orders needs neither.
func sharingShop(t *testing.T) (*core.Core, *stopsEngine) {
	t.Helper()

	repo := newRepo(t, t.TempDir(), "app")
	engine := &stopsEngine{up: map[unitKey]bool{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c := newCore(t, i, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  db: {repo: app, run: process, command: "true", port: 5432, ready: "true", shared: true}
  search: {repo: app, run: process, command: "true", port: 9200, ready: "true", shared: true}
  orders: {repo: app, run: process, command: "true", port: 8080, ready: "true"}
  cms:
    repo: app
    run: process
    command: "true"
    port: 8081
    ready: "true"
    depends_on: [db]
    env: {DB_HOST: "${db.internal_host}"}
  admin:
    repo: app
    run: process
    command: "true"
    port: 8082
    ready: "true"
    env: {SEARCH_URL: "${search.internal_url}"}
`, repo))

	startShop(t, c, "shop-a")

	return c, engine
}

func startShop(t *testing.T, c *core.Core, name string) {
	t.Helper()

	if _, err := c.New(t.Context(), contract.NewRequest{Name: name, Template: "shop"}); err != nil {
		t.Fatal(err)
	}

	upAll(t, c, name)
}

func upAll(t *testing.T, c *core.Core, name string) {
	t.Helper()

	up, err := c.Up(t.Context(), contract.UpRequest{Name: name})
	if err != nil || len(up.Failed) > 0 {
		t.Fatalf("up %s: failed %v, %v", name, up.Failed, err)
	}
}

func rewriteShopTemplate(t *testing.T, c *core.Core, change func(template string) string) {
	t.Helper()

	templates, err := c.Templates(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(templates[0].Dir, "localspace.yaml")

	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	after := change(string(before))
	if after == string(before) {
		t.Fatal("the template did not change")
	}

	if err = os.WriteFile(file, []byte(after), 0o600); err != nil {
		t.Fatal(err)
	}
}

// `lo down --service` stops a shared instance once no service that still runs needs it: cms keeps db through
// depends_on and admin keeps search through a reference. A shared service stops by name, as a service that the
// workspace runs itself does, and `lo down` stops them all.
//
//nolint:paralleltest,tparallel // the cases run in order on one workspace
func TestDownStopsTheSharedInstancesItLeavesUnused(t *testing.T) {
	t.Parallel()

	c, engine := sharingShop(t)

	for _, tc := range []struct {
		name     string
		services []string
		runs     []string
	}{
		{"a service that needs none", []string{"orders"}, []string{"admin", "cms", "db", "search"}},
		{"the only service that depends on one", []string{"cms"}, []string{"admin", "orders", "search"}},
		{"the only service that references one", []string{"admin"}, []string{"cms", "db", "orders"}},
		{"a shared service by name", []string{"db"}, []string{"admin", "cms", "orders", "search"}},
		{"every service that the workspace runs itself, by name", []string{"admin", "cms", "orders"}, nil},
		{"every service", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// What the case before stopped runs again.
			upAll(t, c, "shop-a")

			if _, err := c.Down(t.Context(), "shop-a", tc.services, false); err != nil {
				t.Fatal(err)
			}

			if got := engine.running(); !slices.Equal(got, tc.runs) {
				t.Errorf("%v run, want %v", got, tc.runs)
			}
		})
	}
}

// A shared service that another running workspace uses stays up when `lo down --service` names it.
func TestDownOfASharedServiceLeavesItToAnotherRunningWorkspace(t *testing.T) {
	t.Parallel()

	c, engine := sharingShop(t)
	startShop(t, c, "shop-b")

	if _, err := c.Down(t.Context(), "shop-a", []string{"db"}, false); err != nil {
		t.Fatal(err)
	}

	if got := engine.take(); len(got) > 0 {
		t.Errorf("down --service db stopped %v, which shop-b still uses", got)
	}
}

// A stop works on a workspace whose template is broken. A stop of one service then leaves the shared instances
// running, because the template no longer tells what the services that still run need: lo stops one only once
// nothing can need it. `lo down` still stops them all.
func TestDownOfAServiceKeepsSharedInstancesWhenTheTemplateDoesNotSayWhoNeedsThem(t *testing.T) {
	t.Parallel()

	const orders = `  orders: {repo: app, run: process, command: "true", port: 8080, ready: "true"}` + "\n"

	for _, tc := range []struct {
		name   string
		change func(template string) string
	}{
		{"a template that does not load", func(string) string { return "services: [" }},
		{"a template without a service that runs", func(template string) string {
			return strings.Replace(template, orders, "", 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, engine := sharingShop(t)
			rewriteShopTemplate(t, c, tc.change)

			if _, err := c.Down(t.Context(), "shop-a", []string{"cms"}, false); err != nil {
				t.Fatalf("down --service cms: %v", err)
			}

			if got, want := engine.running(), []string{"admin", "db", "orders", "search"}; !slices.Equal(got, want) {
				t.Errorf("after down --service cms, %v run, want %v", got, want)
			}

			if _, err := c.Down(t.Context(), "shop-a", nil, false); err != nil {
				t.Fatalf("down: %v", err)
			}

			if got := engine.running(); len(got) > 0 {
				t.Errorf("after down, %v still run", got)
			}
		})
	}
}

// `lo restart --service` stops and starts what it names and nothing else: not the shared instances that other
// services need, and not the one that the restarted service needs. A shared service restarts by name, and
// `lo restart` restarts them all.
//
//nolint:paralleltest,tparallel // the cases run in order on one workspace
func TestRestartStopsOnlyWhatItRestarts(t *testing.T) {
	t.Parallel()

	everything := []string{"admin", "cms", "db", "orders", "search"}
	c, engine := sharingShop(t)

	for _, tc := range []struct {
		name     string
		services []string
		stops    []string
	}{
		{"a service that needs no shared one", []string{"orders"}, []string{"orders"}},
		{"a service that depends on a shared one", []string{"cms"}, []string{"cms"}},
		{"a shared service by name", []string{"db"}, []string{"db"}},
		{"every service", nil, everything},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := c.Restart(t.Context(), contract.UpRequest{Name: "shop-a", Services: tc.services})
			if err != nil || len(res.Failed) > 0 {
				t.Fatalf("restart: failed %v, %v", res.Failed, err)
			}

			if got := engine.take(); !slices.Equal(got, tc.stops) {
				t.Errorf("stopped %v, want %v", got, tc.stops)
			}

			if got := engine.running(); !slices.Equal(got, everything) {
				t.Errorf("%v run after the restart, want %v", got, everything)
			}
		})
	}
}
