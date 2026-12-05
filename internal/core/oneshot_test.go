package core_test

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// jobEngine runs containers that never stop, except the oneshot migrate, which exits at once with code.
type jobEngine struct {
	containerEngine

	code    int
	mu      sync.Mutex
	started map[string]contract.Unit
}

func (e *jobEngine) Start(_ context.Context, u contract.Unit) (contract.Handle, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.started[u.Name] = u

	return contract.Handle{"id": u.Name}, nil
}

func (*jobEngine) Status(_ context.Context, u contract.Unit, _ contract.Handle) (string, error) {
	if u.Name == "migrate" {
		return contract.UnitExited, nil
	}

	return contract.UnitRunning, nil
}

func (e *jobEngine) ExitCode(context.Context, contract.Unit, contract.Handle) (int, error) {
	return e.code, nil
}

func jobCore(t *testing.T, code int) (*jobEngine, *core.Core) {
	t.Helper()

	engine := &jobEngine{code: code, started: map[string]contract.Unit{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, contract.DockerEngineService, engine)
	do.ProvideNamedValue[contract.Engine](i, "engine.native", processEngine{})

	c := newCore(t, i, "shop", `
defaults: {ref: develop}
repos: {cli: `+newRepo(t, t.TempDir(), "cli")+`}
services:
  migrate: {image: "migrate:1", oneshot: true, args: [up]}
  web: {image: "web:1", port: 80, ready: "true", depends_on: [migrate], publish: [9090]}
  cli:
    repo: cli
    run: process
    command: "true"
    env: {METRICS_PORT: "${web.ports.9090}"}
`)

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shop"}); err != nil {
		t.Fatal(err)
	}

	return engine, c
}

// A oneshot that exits 0 is done and lets the service that depends on it start; the extra port that service publishes
// gets a host port, which a process reads from ${web.ports.9090}.
func TestAOneshotThatSucceedsLetsItsDependentStart(t *testing.T) {
	t.Parallel()

	engine, c := jobCore(t, 0)

	res, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a", Services: []string{"web"}})
	if err != nil || len(res.Failed) > 0 {
		t.Fatalf("up: %v %v", err, res.Failed)
	}

	status := map[string]string{}
	for _, s := range res.Workspace.Services {
		status[s.Name] = s.Status
	}

	if status["migrate"] != contract.UnitDone || status["web"] != contract.UnitRunning {
		t.Fatalf("statuses %v, want migrate done and web running", status)
	}

	if args := engine.started["migrate"].Args; !slices.Equal(args, []string{"up"}) {
		t.Errorf("migrate ran with args %v", args)
	}

	ports := engine.started["web"].Ports
	if len(ports) != 1 || ports[0].Container != 9090 || ports[0].Host == 9090 {
		t.Fatalf("web published %+v, want 9090 on an allocated host port", ports)
	}

	vars, err := c.Env(t.Context(), "shop-a", "cli", false)
	if err != nil {
		t.Fatal(err)
	}

	if got := envValue(vars, "METRICS_PORT"); got != strconv.Itoa(ports[0].Host) {
		t.Errorf("METRICS_PORT = %s, want the host port %d", got, ports[0].Host)
	}
}

// A oneshot that exits 1 fails, and so does the service that depends on it, which never starts.
func TestAOneshotThatFailsKeepsItsDependentFromStarting(t *testing.T) {
	t.Parallel()

	engine, c := jobCore(t, 1)

	res, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a", Services: []string{"web"}})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(res.Failed, "migrate") || !slices.Contains(res.Failed, "web") {
		t.Fatalf("failed %v, want migrate and web", res.Failed)
	}

	if _, started := engine.started["web"]; started {
		t.Error("web started after its oneshot failed")
	}
}
