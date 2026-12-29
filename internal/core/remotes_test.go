package core_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// fleetEngine runs nothing, but remembers which units it was asked to start and stop, and reports a unit running
// from its start until its stop.
type fleetEngine struct {
	processEngine

	mu      sync.Mutex
	running map[string]bool
	started []string
	stopped []string
}

func (e *fleetEngine) key(u contract.Unit) string { return u.Owner + "/" + u.Name }

func (e *fleetEngine) Start(_ context.Context, u contract.Unit) (contract.Handle, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.running[e.key(u)] = true
	e.started = append(e.started, u.Name)

	return contract.Handle{}, nil
}

func (e *fleetEngine) Status(_ context.Context, u contract.Unit, _ contract.Handle) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.running[e.key(u)] {
		return contract.UnitRunning, nil
	}

	return contract.UnitExited, nil
}

func (e *fleetEngine) Stop(_ context.Context, u contract.Unit, _ contract.Handle) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.running[e.key(u)] = false
	e.stopped = append(e.stopped, u.Name)

	return nil
}

// startsOf counts the starts of the unit called name.
func (e *fleetEngine) startsOf(name string) int {
	e.mu.Lock()
	defer e.mu.Unlock()

	return len(slices.DeleteFunc(slices.Clone(e.started), func(n string) bool { return n != name }))
}

type fakeSecrets map[string]string

func (s fakeSecrets) Resolve(_ context.Context, path string) (string, error) {
	if v, ok := s[path]; ok {
		return v, nil
	}

	return "", contract.Errorf(contract.NotFound, "no secret %s", path)
}

func (fakeSecrets) Set(context.Context, string, string) error { return nil }
func (s fakeSecrets) List(context.Context) ([]string, error) {
	return slices.Sorted(maps.Keys(s)), nil
}

// remoteShop is a core for the shopping template of the tests below: booking runs here or on a remote, payment reads
// it. extra is the booking remotes' ready and the rest of the template.
func remoteShop(t *testing.T, bookingExtra, paymentExtra string) (*core.Core, *fleetEngine) {
	t.Helper()

	root := t.TempDir()
	booking, payment := newRepo(t, root, "booking-service"), newRepo(t, root, "payment-service")
	engine := &fleetEngine{running: map[string]bool{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)
	do.ProvideNamedValue[contract.Secret](i, "secret.file", fakeSecrets{
		"booking/staging_key": "staging-secret", "booking/qa_key": "qa-secret",
	})

	c := newCore(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s, payment-service: %s}
services:
  booking:
    repo: booking-service
    run: process
    command: "true"
    ready: "true"
    port: 8080
    attrs: {api_key: dev-key}
%s
  payment:
    repo: payment-service
    run: process
    command: "true"
%s
    env:
      BOOKING_URL: ${booking.internal_url}
      BOOKING_HOST: ${booking.internal_host}
      BOOKING_API_KEY: ${booking.api_key}
`, booking, payment, bookingExtra, paymentExtra))

	return c, engine
}

const stagingRemote = `
    remotes:
      staging:
        url: https://booking.staging.acme.com
        attrs: {api_key: "${secret:booking/staging_key}"}
`

// One template, three workspaces: booking runs in shop-a, is the template's staging remote in shop-b, and a URL
// entered for shop-c. payment's env follows, and a remote is never started.
func TestReferencesFollowWhereAServiceRuns(t *testing.T) {
	t.Parallel()

	c, engine := remoteShop(t, stagingRemote, "")

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.New(t.Context(), contract.NewRequest{
		Name: "shop-b", Template: "shopping", Picks: map[string]string{"booking": "remote:staging"},
	}); err != nil {
		t.Fatal(err)
	}

	shopC, err := c.New(t.Context(), contract.NewRequest{
		Name: "shop-c", Template: "shopping", Picks: map[string]string{"booking": "https://booking.qa.acme.com"},
		Attrs: map[string]map[string]string{"booking": {"api_key": "${secret:booking/qa_key}"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"shop-a", "shop-b", "shop-c"} {
		if _, err = c.Up(t.Context(), contract.UpRequest{Name: name, Anyway: true}); err != nil {
			t.Fatal(err)
		}
	}

	shopA, err := c.Get(t.Context(), "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	local := fmt.Sprintf("http://127.0.0.1:%d", shopA.Services[0].HostPort)

	checkPaymentEnv(t, c, "shop-a", local, "127.0.0.1", "dev-key", false)
	checkPaymentEnv(
		t,
		c,
		"shop-b",
		"https://booking.staging.acme.com",
		"booking.staging.acme.com",
		"staging-secret",
		true,
	)
	checkPaymentEnv(t, c, "shop-c", "https://booking.qa.acme.com", "booking.qa.acme.com", "qa-secret", true)

	masked, err := c.Env(t.Context(), "shop-b", "payment", false)
	if err != nil {
		t.Fatal(err)
	}

	for _, v := range masked {
		if v.Name == "BOOKING_API_KEY" && v.Value != contract.Masked {
			t.Errorf("a secret from a remote shows as %q", v.Value)
		}
	}

	if n := engine.startsOf("booking"); n != 1 {
		t.Errorf("booking started %d times, want once, in shop-a only", n)
	}

	shopB, err := c.Get(t.Context(), "shop-b")
	if err != nil {
		t.Fatal(err)
	}

	if r := shopB.Services[0].Remote; shopB.Services[0].Name != "booking" || r == nil || r.Name != "staging" ||
		r.URL != "https://booking.staging.acme.com" || r.Status != contract.UnitRemote {
		t.Errorf("shop-b lists booking as %+v", shopB.Services[0])
	}

	if r := shopC.Services[0].Remote; r == nil || r.Name != "" || r.URL != "https://booking.qa.acme.com" {
		t.Errorf("shop-c lists booking as %+v", shopC.Services[0])
	}
}

// checkPaymentEnv reads payment's env in workspace with its secrets revealed, and checks what it holds of booking.
func checkPaymentEnv(t *testing.T, c *core.Core, workspace, url, host, key string, secret bool) {
	t.Helper()

	vars, err := c.Env(t.Context(), workspace, "payment", true)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]contract.EnvVar{}
	for _, v := range vars {
		got[v.Name] = v
	}

	if got["BOOKING_URL"].Value != url || got["BOOKING_HOST"].Value != host ||
		got["BOOKING_API_KEY"].Value != key || got["BOOKING_API_KEY"].Secret != secret {
		t.Errorf("%s: payment reads %+v, want %s, %s and %s (secret %v)", workspace, got, url, host, key, secret)
	}
}

// A remote that lacks what a service reads is refused when the workspace is made, naming the attribute, and what
// cannot work with a remote is refused too.
func TestAWorkspaceRefusesARemoteThatCannotWork(t *testing.T) {
	t.Parallel()

	c, _ := remoteShop(t, stagingRemote, "")

	for _, tc := range []struct {
		name string
		req  contract.NewRequest
		want string
	}{
		{
			"no attribute",
			contract.NewRequest{Picks: map[string]string{"booking": "https://booking.qa.acme.com"}},
			"api_key",
		},
		{
			"unknown remote",
			contract.NewRequest{Picks: map[string]string{"booking": "remote:prod"}},
			"remote:prod",
		},
		{
			"attribute of a local service",
			contract.NewRequest{Attrs: map[string]map[string]string{"booking": {"api_key": "x"}}},
			"booking does not run elsewhere",
		},
		{
			"env of a remote service",
			contract.NewRequest{
				Picks: map[string]string{"booking": "remote:staging"}, Env: map[string]map[string]string{"booking": {"A": "b"}},
			},
			"has no env",
		},
	} {
		tc.req.Name, tc.req.Template = strings.ReplaceAll(tc.name, " ", "-"), "shopping"

		if _, err := c.New(t.Context(), tc.req); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want an error naming %q", tc.name, err, tc.want)
		}
	}
}

// A remote with a ready check reads reachable or unreachable. A service that depends on one that does not answer
// fails, and one that depends on a remote that answers starts. Neither starts the remote.
func TestADependentFailsWhenItsRemoteDoesNotAnswer(t *testing.T) {
	t.Parallel()

	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(healthy.Close)

	c, engine := remoteShop(t, fmt.Sprintf(`
    remotes:
      up: {url: %s, ready: /health, attrs: {api_key: k}}
      down: {url: "http://127.0.0.1:1", ready: /health, attrs: {api_key: k}}
`, healthy.URL), "    depends_on: [booking]")
	c.SetRemoteWait(300 * time.Millisecond)

	for _, name := range []string{"up", "down"} {
		if _, err := c.New(t.Context(), contract.NewRequest{
			Name: "shop-" + name, Template: "shopping", Picks: map[string]string{"booking": "remote:" + name},
		}); err != nil {
			t.Fatal(err)
		}
	}

	for name, want := range map[string]struct {
		failed []string
		status string
	}{
		"up":   {[]string{}, contract.UnitReachable},
		"down": {[]string{"payment"}, contract.UnitUnreachable},
	} {
		res, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-" + name, Anyway: true})
		if err != nil && res.Failure() == nil {
			t.Fatal(err)
		}

		if !slices.Equal(res.Failed, want.failed) {
			t.Errorf("shop-%s: failed %v, want %v", name, res.Failed, want.failed)
		}

		if got := res.Workspace.Services[0].Status; got != want.status {
			t.Errorf("shop-%s: booking is %s, want %s", name, got, want.status)
		}
	}

	if n := engine.startsOf("booking"); n != 0 {
		t.Errorf("booking started %d times; a remote is never started", n)
	}

	if n := engine.startsOf("payment"); n != 1 {
		t.Errorf("payment started %d times, want once: in the workspace whose remote answers", n)
	}
}

// Moving a service to a remote stops it and keeps its worktree; the services that read it start again with the
// remote's address. Moving it back starts it again.
func TestSetMovesAServiceBetweenThisMachineAndARemote(t *testing.T) {
	t.Parallel()

	c, engine := remoteShop(t, stagingRemote, "")

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	up, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a", Anyway: true})
	if err != nil {
		t.Fatal(err)
	}

	worktree := up.Workspace.Sources[0].Path

	moved, err := c.Set(t.Context(), contract.SetRequest{
		Name: "shop-a", Picks: map[string]string{"booking": "remote:staging"},
	})
	if err != nil {
		t.Fatal(err)
	}

	byName := func(ws contract.Workspace) map[string]contract.ServiceState {
		out := map[string]contract.ServiceState{}
		for _, s := range ws.Services {
			out[s.Name] = s
		}

		return out
	}

	if s := byName(moved.Workspace); s["booking"].Remote == nil || s["payment"].Status != contract.UnitRunning {
		t.Errorf("after the move: %+v", s)
	}

	if _, err = os.Stat(worktree); err != nil {
		t.Errorf("the worktree of booking is gone: %v", err)
	}

	if !slices.Contains(engine.stopped, "booking") || engine.startsOf("payment") != 2 {
		t.Errorf("stopped %v, payment started %d times: booking must stop and payment start again", engine.stopped,
			engine.startsOf("payment"))
	}

	vars, err := c.Env(t.Context(), "shop-a", "payment", true)
	if err != nil {
		t.Fatal(err)
	}

	if got := envValue(vars, "BOOKING_URL"); got != "https://booking.staging.acme.com" {
		t.Errorf("payment reads %s after the move", got)
	}

	back, err := c.Set(t.Context(), contract.SetRequest{Name: "shop-a", Picks: map[string]string{"booking": "develop"}})
	if err != nil {
		t.Fatal(err)
	}

	if s := byName(back.Workspace); s["booking"].Remote != nil || s["booking"].Status != contract.UnitRunning ||
		engine.startsOf("booking") != 2 {
		t.Errorf("after the move back: %+v, booking started %d times", s["booking"], engine.startsOf("booking"))
	}
}

func envValue(vars []contract.EnvVar, name string) string {
	for _, v := range vars {
		if v.Name == name {
			return v.Value
		}
	}

	return ""
}

// A service that moves back to this machine from a remote, in a workspace that does not run, is listed at once as
// a stopped local service, though the workspace was made without a unit for it.
func TestSetListsAServiceThatMovesBackAsStopped(t *testing.T) {
	t.Parallel()

	c, _ := remoteShop(t, stagingRemote, "")

	if _, err := c.New(t.Context(), contract.NewRequest{
		Name: "shop-a", Template: "shopping", Picks: map[string]string{"booking": "remote:staging"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Set(
		t.Context(),
		contract.SetRequest{Name: "shop-a", Picks: map[string]string{"booking": "local"}},
	); err != nil {
		t.Fatal(err)
	}

	ws, err := c.Get(t.Context(), "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	for _, s := range ws.Services {
		if s.Name == "booking" {
			if s.Remote != nil || s.Status != contract.UnitStopped || s.Run != contract.RunProcess {
				t.Errorf("booking is %+v, want a stopped local process", s)
			}

			return
		}
	}

	t.Errorf("booking is not listed: %+v", ws.Services)
}
