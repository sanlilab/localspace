package core_test

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// liveEngine is an engine whose units all run, for a test that moves routes and ports and starts nothing.
type liveEngine struct{ processEngine }

func (liveEngine) Runs() []contract.RunKind {
	return []contract.RunKind{contract.RunProcess, contract.RunContainer}
}

func (liveEngine) Status(context.Context, contract.Unit, contract.Handle) (string, error) {
	return contract.UnitRunning, nil
}

// routeProxy keeps the routes it was last given.
type routeProxy struct {
	mu     sync.Mutex
	routes []contract.Route
}

func (p *routeProxy) Apply(_ context.Context, routes []contract.Route, _ contract.ProxyPorts) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.routes = routes

	return nil
}

func (*routeProxy) URL(host string, _ bool, _ contract.ProxyPorts) string { return "https://" + host }

func (*routeProxy) Upstream(loopback string, hostPort int) contract.Address {
	return contract.Address{Host: loopback, Port: hostPort}
}

func (*routeProxy) Status(context.Context) (contract.ProxyStatus, error) {
	return contract.ProxyStatus{State: contract.UnitRunning, Ports: contract.ProxyPorts{HTTP: 7080, HTTPS: 7443}}, nil
}

func (*routeProxy) TrustCA(context.Context) (contract.CATrust, error) { return contract.CATrust{}, nil }

// upstreamOf is where the proxy sends host, or 0 when it has no route for it.
func (p *routeProxy) upstreamOf(host string) int {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, r := range p.routes {
		if r.Host == host {
			return r.Upstream.Port
		}
	}

	return 0
}

// freePort is a port nothing listens on now.
func freePort(t *testing.T) int {
	t.Helper()

	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = l.Close() }()

	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address is %T", l.Addr())
	}

	return addr.Port
}

// aliasShop is two workspaces of a template whose front end has the alias sso.acme.com, with their fronts running.
type aliasShop struct {
	t             *testing.T
	c             *core.Core
	proxy         *routeProxy
	store         *state.Store
	hostPorts     map[string]int
	ids           map[string]string
	canonicalPort int
}

const ssoAlias = "sso.acme.com"

// newAliasShop needs XDG_CONFIG_HOME in a temporary directory, which the domains it approves go to.
func newAliasShop(t *testing.T) *aliasShop {
	t.Helper()

	s := &aliasShop{
		t: t, proxy: &routeProxy{}, canonicalPort: freePort(t),
		hostPorts: map[string]int{"shop-1": 21001, "shop-2": 21002}, ids: map[string]string{},
	}

	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", liveEngine{})
	do.ProvideNamedValue[contract.Engine](i, "engine.docker", liveEngine{})
	do.ProvideNamedValue[contract.Proxy](i, "proxy.caddy", s.proxy)

	web := newRepo(t, t.TempDir(), "web")

	var home string

	s.c, home = newCoreAt(t, i, "shop", fmt.Sprintf(`
domains: [acme.com]
defaults: {ref: develop}
repos: {web: %s}
services:
  front:
    repo: web
    run: process
    command: "true"
    port: %d
    expose: true
    aliases: [%s]
`, web, s.canonicalPort, ssoAlias))

	// Another handle on the state writes what a lo that started the services recorded.
	var err error
	if s.store, err = state.Open(t.Context(), filepath.Join(home, "localspace.db")); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = s.store.Shutdown(context.WithoutCancel(t.Context())) })

	for name, hostPort := range s.hostPorts {
		s.start(name, hostPort)
	}

	return s
}

// start makes workspace name and records its front as running on hostPort.
func (s *aliasShop) start(name string, hostPort int) {
	s.t.Helper()

	ws, err := s.c.New(s.t.Context(), contract.NewRequest{Name: name, Template: "shop", AllowDomains: true})
	if err != nil {
		s.t.Fatal(err)
	}

	s.ids[name] = ws.ID

	if err = s.store.Q().SetUnitStarted(s.t.Context(), db.SetUnitStartedParams{
		Status: contract.UnitRunning, Handle: sql.NullString{String: "{}", Valid: true},
		HostPort: sql.NullInt64{Int64: int64(hostPort), Valid: true},
		Loopback: sql.NullString{String: "127.0.0.1", Valid: true},
		Owner:    ws.ID, Name: "front",
	}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *aliasShop) checkout(name string, hostsOnly bool) contract.CheckoutResult {
	s.t.Helper()

	r, err := s.c.Checkout(s.t.Context(), name, hostsOnly)
	if err != nil {
		s.t.Fatalf("checkout %s: %v", name, err)
	}

	return r
}

// wantAlias fails unless the proxy sends the alias to the front of workspace name, or nowhere when name is empty.
func (s *aliasShop) wantAlias(name string) {
	s.t.Helper()

	if got, want := s.proxy.upstreamOf(ssoAlias), s.hostPorts[name]; got != want {
		s.t.Fatalf("%s reaches %d, want the front of %q (%d)", ssoAlias, got, name, want)
	}
}

// An alias is a fixed name such as an SSO callback origin: every workspace keeps its own URL, and a checkout points
// the alias at one of them, taking it from the one that had it without stopping that one.
func TestCheckoutMovesAnAliasWithoutStoppingItsHolder(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	s := newAliasShop(t)

	s.wantAlias("")

	if r := s.checkout("shop-2", true); len(r.Ports) != 0 || len(r.Aliases) != 1 || r.Aliases[0].Host != ssoAlias {
		t.Fatalf("checkout --hosts: %+v", r)
	}

	s.wantAlias("shop-2")

	// The plan for shop-1 says whom the alias is taken from.
	plan, err := s.c.CheckoutPlan(t.Context(), "shop-1", true)
	if err != nil {
		t.Fatal(err)
	}

	if len(plan.Aliases) != 1 || plan.Aliases[0].From == nil || plan.Aliases[0].From.Workspace != "shop-2" {
		t.Fatalf("plan: %+v, want the alias taken from shop-2", plan.Aliases)
	}

	s.checkout("shop-1", true)
	s.wantAlias("shop-1")

	units, err := s.store.Q().ListUnits(t.Context(), s.ids["shop-2"])
	if err != nil || len(units) != 1 || units[0].Status != contract.UnitRunning {
		t.Fatalf("shop-2 after the alias moved: %+v (%v), want its front running", units, err)
	}

	for name, hostPort := range s.hostPorts {
		own := fmt.Sprintf("front.%s.lo", name)
		if got := s.proxy.upstreamOf(own); got != hostPort {
			t.Errorf("%s reaches %d, want %d", own, got, hostPort)
		}
	}
}

// A full checkout moves the template's port with the alias, the workspace lists the alias it holds, and a release
// frees both.
func TestCheckoutMovesThePortWithTheAliasAndReleaseFreesBoth(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	s := newAliasShop(t)

	if r := s.checkout(
		"shop-2",
		false,
	); len(r.Ports) != 1 || r.Ports[0].Port != s.canonicalPort ||
		len(r.Aliases) != 1 {
		t.Fatalf("checkout: %+v", r)
	}

	s.wantAlias("shop-2")

	listed, err := s.c.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, ws := range listed {
		var want []string
		if ws.Name == "shop-2" {
			want = []string{ssoAlias}
		}

		if got := ws.Services[0].Aliases; !slices.Equal(got, want) {
			t.Errorf("%s lists aliases %v, want %v", ws.Name, got, want)
		}
	}

	held, err := s.c.ReleaseCheckout(t.Context())
	if err != nil || len(held.Ports) != 1 || len(held.Aliases) != 1 || held.Aliases[0].Workspace != "shop-2" {
		t.Fatalf("release: %+v (%v)", held, err)
	}

	s.wantAlias("")

	if after, checkErr := s.c.Checkouts(t.Context()); checkErr != nil || !after.Empty() {
		t.Fatalf("after the release: %+v (%v)", after, checkErr)
	}
}

// A removed workspace frees the aliases it holds.
func TestRemovingAWorkspaceFreesItsAlias(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	s := newAliasShop(t)

	s.checkout("shop-2", true)

	if _, err := s.c.Remove(t.Context(), "shop-2", false); err != nil {
		t.Fatal(err)
	}

	s.wantAlias("")
}
