package core_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// hungryEngine is a [watchedEngine] whose every running unit uses more memory than any machine has free.
type hungryEngine struct {
	watchedEngine
}

func (*hungryEngine) Stats(_ context.Context, _ string, hs []contract.Handle) (map[int]contract.Stats, error) {
	out := make(map[int]contract.Stats, len(hs))
	for i := range hs {
		out[i] = contract.Stats{Memory: 1 << 60}
	}

	return out, nil
}

func (*hungryEngine) Capacity(context.Context, string) (contract.Capacity, error) {
	return contract.Capacity{}, nil
}

// Once a template's workspaces were recorded using more memory than the machine has free, starting another asks
// first, while starting one already running takes nothing more. A need counting running units again, or a check that
// Anyway does not lift, would block every start.
func TestUpRefusesAStartTheMachineIsShortForUntilAnyway(t *testing.T) {
	t.Parallel()

	booking := newRepo(t, t.TempDir(), "booking-service")
	engine := &hungryEngine{watchedEngine{onStop: func() {}}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c, home := newCoreAt(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true"}
`, booking))
	ctx := t.Context()

	for _, name := range []string{"shop-a", "shop-b"} {
		if _, err := c.New(ctx, contract.NewRequest{Name: name, Template: "shopping"}); err != nil {
			t.Fatal(err)
		}
	}

	// Nothing recorded yet: nothing is asked.
	if _, err := c.Up(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	startedLongAgo(t, c, home, "shop-a", "booking")

	if err := c.RecordUsage(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Errorf("up of a running workspace: %v, want it to need nothing more", err)
	}

	_, err := c.Up(ctx, contract.UpRequest{Name: "shop-b"})
	if _, short := errors.AsType[*contract.ShortError](err); !short {
		t.Fatalf("up of shop-b: %v, want a ShortError", err)
	}

	if _, err = c.Up(ctx, contract.UpRequest{Name: "shop-b", Anyway: true}); err != nil {
		t.Errorf("up of shop-b anyway: %v", err)
	}
}

// startedLongAgo records that the service unit of workspace started an hour ago: memory counts once a unit has
// settled.
func startedLongAgo(t *testing.T, c *core.Core, home, workspace, unit string) {
	t.Helper()

	store, err := state.Open(t.Context(), filepath.Join(home, "localspace.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Shutdown(context.WithoutCancel(t.Context())) })

	ws, err := c.Get(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}

	if err = store.Q().SetUnitStartedAt(t.Context(), db.SetUnitStartedAtParams{
		StartedAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), Owner: ws.ID, Name: unit,
	}); err != nil {
		t.Fatal(err)
	}
}

// A lo that runs for days, such as lo mcp, follows the usage switch of config.yaml as the dashboard, which is
// another lo, saves it: with the switch off it records nothing, so a start asks nothing, and with the switch on
// again it records.
func TestARunningLoFollowsTheUsageSwitchOfTheFile(t *testing.T) {
	t.Parallel()

	booking := newRepo(t, t.TempDir(), "booking-service")
	engine := &hungryEngine{watchedEngine{onStop: func() {}}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c, home, file := newCoreOnFile(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true"}
`, booking))
	ctx := t.Context()

	for _, name := range []string{"shop-a", "shop-b", "shop-c"} {
		if _, err := c.New(ctx, contract.NewRequest{Name: name, Template: "shopping"}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := c.Up(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	startedLongAgo(t, c, home, "shop-a", "booking")

	write(t, file, "usage:\n  record: false\n")

	if err := c.RecordUsage(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(ctx, contract.UpRequest{Name: "shop-b"}); err != nil {
		t.Fatalf("up of shop-b with the switch off: %v, want a start that asks nothing", err)
	}

	write(t, file, "usage:\n  record: true\n")

	if err := c.RecordUsage(ctx); err != nil {
		t.Fatal(err)
	}

	_, err := c.Up(ctx, contract.UpRequest{Name: "shop-c"})
	if _, short := errors.AsType[*contract.ShortError](err); !short {
		t.Errorf("up of shop-c with the switch on again: %v, want a ShortError", err)
	}
}
