package core_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// linkedCore is a core with two templates: backend runs api, frontend runs web, which reaches api of a backend
// workspace through the external part api, whose sources frontendExternal gives. Both repositories have the branch
// feature-x.
func linkedCore(t *testing.T, frontendExternal string) *core.Core {
	t.Helper()

	c, _ := linkedCoreAt(t, frontendExternal)

	return c
}

// linkedCoreAt is [linkedCore] that also returns the state of the core.
func linkedCoreAt(t *testing.T, frontendExternal string) (*core.Core, *state.Store) {
	t.Helper()

	root := t.TempDir()
	backend, frontend := newRepo(t, root, "backend"), newRepo(t, root, "frontend")
	git(t, backend, "branch", "feature-x")
	git(t, frontend, "branch", "feature-x")

	templates := map[string]string{
		"backend": fmt.Sprintf(`
defaults: {ref: develop}
repos: {backend: %s}
services:
  api: {repo: backend, run: process, command: "true", ready: "true", port: 8080, attrs: {api_key: dev-key}}
`, backend),
		"frontend": fmt.Sprintf(`
defaults: {ref: develop}
repos: {frontend: %s}
external:
  api:
%s
services:
  web:
    repo: frontend
    run: process
    command: "true"
    depends_on: [api]
    env:
      API_URL: ${api.internal_url}
      API_KEY: ${api.api_key}
`, frontend, frontendExternal),
	}

	dir := t.TempDir()

	for name, yaml := range templates {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dir, name, "localspace.yaml"), []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	home := t.TempDir()

	store, err := state.Open(t.Context(), filepath.Join(home, "localspace.db"))
	if err != nil {
		t.Fatal(err)
	}

	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", &fleetEngine{running: map[string]bool{}})

	t.Cleanup(func() { _ = store.Shutdown(context.WithoutCancel(t.Context())) })

	return core.New(config.Fixed(config.Settings{Templates: []string{dir}}), home, store, i), store
}

func mustNew(t *testing.T, c *core.Core, name, tmpl string, picks map[string]string) {
	t.Helper()

	if _, err := c.New(t.Context(), contract.NewRequest{Name: name, Template: tmpl, Picks: picks}); err != nil {
		t.Fatal(err)
	}
}

// service is service name of workspace ws.
func service(t *testing.T, c *core.Core, ws, name string) contract.ServiceState {
	t.Helper()

	w, err := c.Get(t.Context(), ws)
	if err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(w.Services, func(s contract.ServiceState) bool { return s.Name == name })
	if i < 0 {
		t.Fatalf("%s has no service %s: %+v", ws, name, w.Services)
	}

	return w.Services[i]
}

// envOf is variable key of service svc of workspace ws, secrets shown.
func envOf(t *testing.T, c *core.Core, ws, key string) string {
	t.Helper()

	vars, err := c.Env(t.Context(), ws, "web", true)
	if err != nil {
		t.Fatal(err)
	}

	return envValue(vars, key)
}

const backendOnBranchElseDevelop = `
    from:
      - workspace: {template: backend, ref: same}
      - workspace: {template: backend, ref: develop}
    service: api
    start: true
`

// A frontend workspace on feature-x reaches api of the backend workspace on feature-x, starting it first; falls back
// to the develop backend once that one is gone, which gives web a change to restart for; and a backend that a running web uses
// does not stop without force.
func TestAnExternalPartReachesTheBackendOnTheSameBranch(t *testing.T) {
	t.Parallel()

	c := linkedCore(t, backendOnBranchElseDevelop)
	mustNew(t, c, "back-develop", "backend", nil)
	mustNew(t, c, "back-x", "backend", map[string]string{"api": "feature-x"})
	mustNew(t, c, "front-x", "frontend", map[string]string{"web": "feature-x"})

	res, err := c.Up(t.Context(), contract.UpRequest{Name: "front-x"})
	if err != nil || len(res.Failed) > 0 {
		t.Fatalf("up: %v %+v", err, res.Failed)
	}

	apiX := service(t, c, "back-x", "api")
	if apiX.Status != contract.UnitRunning || service(t, c, "back-develop", "api").Status == contract.UnitRunning {
		t.Fatalf("api of back-x is %s; only it should run", apiX.Status)
	}

	if got, want := envOf(
		t,
		c,
		"front-x",
		"API_URL",
	), "http://127.0.0.1:"+strconv.Itoa(
		apiX.HostPort,
	); got != want {
		t.Errorf("API_URL = %s, want %s", got, want)
	}

	if got := envOf(t, c, "front-x", "API_KEY"); got != "dev-key" {
		t.Errorf("API_KEY = %s, want the backend's own attribute", got)
	}

	var e *contract.Error
	_, err = c.Down(t.Context(), "back-x", nil, false)
	if !errors.As(err, &e) || e.Code != contract.Conflict || !contract.IsForceable(err) {
		t.Fatalf("down of a backend in use: %v, want a conflict that force overrides", err)
	}

	if _, err = c.Remove(t.Context(), "back-x", true); err != nil {
		t.Fatal(err)
	}

	if web := service(t, c, "front-x", "web"); !slices.ContainsFunc(web.Changes, func(ch contract.Change) bool {
		return ch.Field == "external.api"
	}) {
		t.Fatalf("changes = %+v, want external.api once api resolves to back-develop", web.Changes)
	}

	if _, err = c.Restart(t.Context(), contract.UpRequest{Name: "front-x", Services: []string{"web"}}); err != nil {
		t.Fatal(err)
	}

	apiDevelop := service(t, c, "back-develop", "api")
	want := "http://127.0.0.1:" + strconv.Itoa(apiDevelop.HostPort)

	if got := envOf(t, c, "front-x", "API_URL"); got != want || apiDevelop.Status != contract.UnitRunning {
		t.Errorf("after restart API_URL = %s (api %s), want %s from a running back-develop", got,
			apiDevelop.Status, want)
	}

	if web := service(t, c, "front-x", "web"); len(web.Changes) > 0 {
		t.Errorf("changes = %+v after the restart", web.Changes)
	}
}

// With no backend on the branch and nothing to fall back to, web does not start and the part says why; with create,
// the start makes the backend workspace for the branch and runs it.
func TestAnExternalPartWithNoSourceFailsOrCreatesOne(t *testing.T) {
	t.Parallel()

	c := linkedCore(t, `
    from:
      - workspace: {template: backend, ref: same}
    service: api
`)
	mustNew(t, c, "front-x", "frontend", map[string]string{"web": "feature-x"})

	res, err := c.Up(t.Context(), contract.UpRequest{Name: "front-x"})
	if err != nil {
		t.Fatal(err)
	}

	ws, err := c.Get(t.Context(), "front-x")
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(res.Failed, "web") || len(ws.External) != 1 ||
		ws.External[0].Status != contract.UnitUnresolved {
		t.Fatalf("failed %v, external %+v: want web failed and api unresolved", res.Failed, ws.External)
	}

	c = linkedCore(t, `
    from:
      - workspace: {template: backend, ref: same}
    service: api
    create: true
`)
	mustNew(t, c, "front-x", "frontend", map[string]string{"web": "feature-x"})

	if res, err = c.Up(t.Context(), contract.UpRequest{Name: "front-x"}); err != nil || len(res.Failed) > 0 {
		t.Fatalf("up: %v %+v", err, res.Failed)
	}

	if api := service(t, c, "feature-x", "api"); api.Status != contract.UnitRunning {
		t.Fatalf("the made backend's api is %s", api.Status)
	}
}

// Workspaces of related repositories pair by their development context, not by the name of their branch: the
// frontend on feature-x reaches the backend of its context on another branch. While that backend is stopped the part
// takes preprod and starts nothing; once it runs, the part reaches it.
func TestAnExternalPartPairsByContextAndElseTakesPreprod(t *testing.T) {
	t.Parallel()

	c := linkedCore(t, `
    from:
      - workspace: {template: backend, context: same}
      - {name: preprod, url: "http://preprod.example.test", attrs: {api_key: prod-key}}
    service: api
`)
	mustNewIn(t, c, contract.NewRequest{Name: "back-other", Template: "backend", Context: "XYZ-9"})
	mustNewIn(t, c, contract.NewRequest{
		Name: "back-abc", Template: "backend", Picks: map[string]string{"api": "feature-x"}, Context: "ABC-123",
	})
	mustNewIn(t, c, contract.NewRequest{Name: "front-ui", Template: "frontend", Match: "ABC-123"})

	if ws, err := c.Get(t.Context(), "front-ui"); err != nil || ws.Context != "ABC-123" {
		t.Fatalf("context of front-ui = %q (%v): --match sets it", ws.Context, err)
	}

	if res, err := c.Up(t.Context(), contract.UpRequest{Name: "front-ui"}); err != nil || len(res.Failed) > 0 {
		t.Fatalf("up: %v %+v", err, res.Failed)
	}

	if got := envOf(t, c, "front-ui", "API_URL"); !strings.Contains(got, "preprod.example.test") {
		t.Errorf("API_URL = %s with the backend stopped, want preprod", got)
	}

	if api := service(t, c, "back-abc", "api"); api.Status == contract.UnitRunning {
		t.Fatal("the stopped backend was started")
	}

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "back-abc"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Restart(t.Context(), contract.UpRequest{Name: "front-ui", Services: []string{"web"}}); err != nil {
		t.Fatal(err)
	}

	want := "http://127.0.0.1:" + strconv.Itoa(service(t, c, "back-abc", "api").HostPort)
	if got := envOf(t, c, "front-ui", "API_URL"); got != want {
		t.Errorf("API_URL = %s with the backend running, want %s", got, want)
	}

	// A context moves with lo set; empty clears it.
	cleared := ""
	if res, err := c.Set(t.Context(), contract.SetRequest{Name: "front-ui", Context: &cleared}); err != nil ||
		res.Workspace.Context != "" {
		t.Fatalf("set --context '': %v, context %q", err, res.Workspace.Context)
	}
}

func mustNewIn(t *testing.T, c *core.Core, r contract.NewRequest) {
	t.Helper()

	if _, err := c.New(t.Context(), r); err != nil {
		t.Fatal(err)
	}
}

const backendOfContext = `
    from: [{workspace: {template: backend, context: same}}]
    service: api
`

// pairedCore has shop-a, whose web runs and reaches api of api-a, the one backend in its context.
func pairedCore(t *testing.T) (*core.Core, *state.Store) {
	t.Helper()

	c, store := linkedCoreAt(t, backendOfContext)
	mustNewIn(t, c, contract.NewRequest{Name: "api-a", Template: "backend", Context: "ABC-123"})
	mustNewIn(t, c, contract.NewRequest{Name: "shop-a", Template: "frontend", Context: "ABC-123"})

	for _, name := range []string{"api-a", "shop-a"} {
		if res, err := c.Up(t.Context(), contract.UpRequest{Name: name}); err != nil || len(res.Failed) > 0 {
			t.Fatalf("up %s: %+v, %v", name, res, err)
		}
	}

	return c, store
}

func TestAServiceKeepsRunningWhenItsPartBecomesAmbiguous(t *testing.T) {
	t.Parallel()

	c, _ := pairedCore(t)
	mustNewIn(t, c, contract.NewRequest{Name: "api-b", Template: "backend", Context: "ABC-123"})

	res, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"})
	if err != nil || len(res.Failed) > 0 || res.Workspace.Status != contract.StatusUp {
		t.Fatalf("shop-a is %s, failed %q, %v", res.Workspace.Status, res.Failed, err)
	}

	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "web keeps running") ||
		!strings.Contains(res.Warnings[0], "api-a, api-b") {
		t.Errorf("warnings %q, want one that names both backends", res.Warnings)
	}

	if web := service(t, c, "shop-a", "web"); web.Status != contract.UnitRunning {
		t.Errorf("web is %s", web.Status)
	}

	wantInUse(t, c, "api-a")

	// One that does not run cannot choose between the two, so it fails as before.
	if _, err = c.Down(t.Context(), "shop-a", nil, false); err != nil {
		t.Fatal(err)
	}

	if res, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil || len(res.Failed) != 1 {
		t.Errorf("failed %q, %v, want web", res.Failed, err)
	}
}

func TestAFailedServiceWhoseProcessRunsStillUsesTheBackend(t *testing.T) {
	t.Parallel()

	c, store := pairedCore(t)

	row, err := store.Q().GetWorkspaceByName(t.Context(), "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	if err = store.Q().SetUnitStatus(t.Context(), db.SetUnitStatusParams{
		Status: contract.UnitFailed, Owner: row.ID, Name: "web",
	}); err != nil {
		t.Fatal(err)
	}

	wantInUse(t, c, "api-a")
}

// wantInUse checks that workspace name neither stops nor goes without force, because shop-a uses it.
func wantInUse(t *testing.T, c *core.Core, name string) {
	t.Helper()

	_, down := c.Down(t.Context(), name, nil, false)
	_, remove := c.Remove(t.Context(), name, false)

	for _, err := range []error{down, remove} {
		if err == nil || !strings.Contains(err.Error(), "shop-a/web reads api") {
			t.Errorf("error %v, want one that names shop-a", err)
		}
	}
}
