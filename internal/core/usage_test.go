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

	// Memory counts once a unit has settled, so shop-a's booking started long ago.
	store, err := state.Open(ctx, filepath.Join(home, "localspace.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Shutdown(context.WithoutCancel(ctx)) })

	ws, err := c.Get(ctx, "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	if err = store.Q().SetUnitStartedAt(ctx, db.SetUnitStartedAtParams{
		StartedAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), Owner: ws.ID, Name: "booking",
	}); err != nil {
		t.Fatal(err)
	}

	if err = c.RecordUsage(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err = c.Up(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Errorf("up of a running workspace: %v, want it to need nothing more", err)
	}

	_, err = c.Up(ctx, contract.UpRequest{Name: "shop-b"})
	if _, short := errors.AsType[*contract.ShortError](err); !short {
		t.Fatalf("up of shop-b: %v, want a ShortError", err)
	}

	if _, err = c.Up(ctx, contract.UpRequest{Name: "shop-b", Anyway: true}); err != nil {
		t.Errorf("up of shop-b anyway: %v", err)
	}
}
