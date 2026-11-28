package core_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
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

// The dashboard draws a badge from the status it reads after an event, not from the events, so a status that only
// flashes by between two of its reads never shows: a restart must read restarting from before it stops a service
// until the service is ready again, and a stop must read stopping while the engine stops it.
func TestRestartAndStopReadSoUntilTheySettle(t *testing.T) {
	t.Parallel()

	booking := newRepo(t, t.TempDir(), "booking-service")
	engine := &watchedEngine{}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c := newCore(t, i, "shopping", fmt.Sprintf(`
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

	if _, err = c.Down(t.Context(), "shop-a", nil); err != nil {
		t.Fatal(err)
	}

	if want = []string{"stop: stopping"}; !slices.Equal(seen, want) || status() != contract.UnitStopped {
		t.Errorf("down read %q then %s, want %q then stopped", seen, status(), want)
	}
}
