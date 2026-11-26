package core_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// The dashboard learns about changes only through events; a service that dies on its own must produce one, or the
// page keeps showing it running.
func TestAServiceThatStoppedIsReportedAsAnEvent(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	booking := newRepo(t, root, "booking-service")

	c := newCore(t, withProcessEngine(), "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true"}
`, booking))

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	// The test engine reports every process exited, as a process that ended right after starting is.
	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.List(t.Context()); err != nil {
		t.Fatal(err)
	}

	events, err := c.Events(t.Context(), 0, 100)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(events, func(e contract.Event) bool {
		return e.Type == contract.EventUnitExited && e.Unit == "booking"
	}) {
		t.Fatalf("no unit.exited event for booking in %+v", events)
	}
}
