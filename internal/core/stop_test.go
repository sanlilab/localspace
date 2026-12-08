package core_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

// lo stop stops every workspace that runs, and leaves one that never started as it is. It removes nothing: the
// stopped workspace starts again with lo up.
func TestStopStopsEveryRunningWorkspace(t *testing.T) {
	// The supervisor's login service is named after the home, so this test never reaches the real one.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LOCALSPACE_HOME", t.TempDir())

	repo := newRepo(t, t.TempDir(), "web")
	engine := &fleetEngine{running: map[string]bool{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c := newCore(t, i, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {web: %s}
services:
  web: {repo: web, run: process, command: "true"}
`, repo))

	for _, name := range []string{"shop-a", "shop-b", "shop-c"} {
		mustNew(t, c, name, "shop", nil)
	}

	for _, name := range []string{"shop-a", "shop-c"} {
		if _, err := c.Up(t.Context(), contract.UpRequest{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	stopped, err := c.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(stopped.Workspaces, []string{"shop-a", "shop-c"}) {
		t.Errorf("stopped %v, want shop-a and shop-c", stopped.Workspaces)
	}

	for name, want := range map[string]string{
		"shop-a": contract.StatusDown, "shop-b": contract.StatusCreated, "shop-c": contract.StatusDown,
	} {
		if ws, _ := c.Get(t.Context(), name); ws.Status != want {
			t.Errorf("%s is %s, want %s", name, ws.Status, want)
		}
	}

	if stopped.Supervisor {
		t.Error("stopped a supervisor service that this home never installed")
	}

	again, err := c.Stop(t.Context())
	if err != nil || len(again.Workspaces) != 0 {
		t.Errorf("a second lo stop stopped %v: %v", again.Workspaces, err)
	}

	if _, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatalf("lo up after lo stop: %v", err)
	}
}
