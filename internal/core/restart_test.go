package core_test

import (
	"context"
	"fmt"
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

// watchedEngine runs nothing: a unit runs from its start until its stop, and onStop sees the state as it stops one.
type watchedEngine struct {
	processEngine

	mu      sync.Mutex
	stopped bool
	onStop  func()
}

func (e *watchedEngine) Start(context.Context, contract.Unit) (contract.Handle, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.stopped = false

	return contract.Handle{}, nil
}

func (e *watchedEngine) Status(context.Context, contract.Unit, contract.Handle) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.stopped {
		return contract.UnitExited, nil
	}

	return contract.UnitRunning, nil
}

func (e *watchedEngine) Stop(context.Context, contract.Unit, contract.Handle) error {
	e.onStop()

	e.mu.Lock()
	defer e.mu.Unlock()

	e.stopped = true

	return nil
}

// upWatched returns a core whose workspace shop-a runs one process service, booking, on a [watchedEngine], and the
// core's home.
func upWatched(t *testing.T) (*core.Core, *watchedEngine, string) {
	t.Helper()

	booking := newRepo(t, t.TempDir(), "booking-service")
	engine := &watchedEngine{onStop: func() {}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c, home := newCoreAt(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true"}
`, booking))

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	return c, engine, home
}

// The dashboard draws a badge from the status it reads after an event, not from the events, so a status that only
// flashes by between two of its reads never shows: a restart must read restarting from before it stops a service
// until the service is ready again, and a stop must read stopping while the engine stops it.
func TestRestartAndStopReadSoUntilTheySettle(t *testing.T) {
	t.Parallel()

	c, engine, _ := upWatched(t)

	// Another process reading the workspace mid-operation, as the dashboard does.
	status := func() string {
		ws, err := c.Get(t.Context(), "shop-a")
		if err != nil {
			t.Error(err)

			return ""
		}

		return ws.Services[0].Status
	}

	var seen []string

	engine.onStop = func() { seen = append(seen, "stop: "+status()) }

	_, err := c.Restart(t.Context(), contract.UpRequest{Name: "shop-a", Progress: func(ev contract.Event) {
		if ev.Unit == "booking" {
			seen = append(seen, ev.Type+": "+status())
		}
	}})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"unit.restarting: restarting",
		"stop: restarting",
		"unit.starting: restarting", // starting booking
		"unit.starting: restarting", // started booking
		"unit.ready: running",
	}
	if !slices.Equal(seen, want) {
		t.Errorf("restart read %q, want %q", seen, want)
	}

	seen = nil

	if _, err = c.Down(t.Context(), "shop-a", nil, false); err != nil {
		t.Fatal(err)
	}

	if want = []string{"stop: stopping"}; !slices.Equal(seen, want) || status() != contract.UnitStopped {
		t.Errorf("down read %q then %s, want %q then stopped", seen, status(), want)
	}
}

// A lo killed in the middle of a restart (SIGKILL, so no deferred cleanup runs) leaves the workspace starting and its
// service restarting. Once its lock is free, the next read must settle both from the engine, or the badge and the
// logo spin for good.
func TestARestartKilledMidwayIsSettledByTheNextRead(t *testing.T) {
	t.Parallel()

	c, engine, home := upWatched(t)

	ws, err := c.Get(t.Context(), "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	// Another handle on the state, writing what the killed lo had recorded.
	store, err := state.Open(t.Context(), filepath.Join(home, "localspace.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Shutdown(t.Context()) })

	for _, tc := range []struct {
		stopped         bool
		unit, workspace string
	}{
		{stopped: false, unit: contract.UnitRunning, workspace: contract.StatusUp},  // killed once booking started
		{stopped: true, unit: contract.UnitStopped, workspace: contract.StatusDown}, // killed once booking stopped
	} {
		engine.mu.Lock()
		engine.stopped = tc.stopped
		engine.mu.Unlock()

		if _, err = store.Q().SetWorkspaceStatus(t.Context(), db.SetWorkspaceStatusParams{
			Status: contract.StatusStarting, ID: ws.ID,
		}); err != nil {
			t.Fatal(err)
		}

		if err = store.Q().SetUnitStatus(t.Context(), db.SetUnitStatusParams{
			Status: contract.UnitRestarting, Owner: ws.ID, Name: "booking",
		}); err != nil {
			t.Fatal(err)
		}

		got, getErr := c.Get(t.Context(), "shop-a")
		if getErr != nil {
			t.Fatal(getErr)
		}

		if got.Services[0].Status != tc.unit || got.Status != tc.workspace {
			t.Errorf("engine stopped=%t: read %s with booking %s, want %s with %s",
				tc.stopped, got.Status, got.Services[0].Status, tc.workspace, tc.unit)
		}
	}
}
