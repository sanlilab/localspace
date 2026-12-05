package core_test

import (
	"context"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// memoryEngine is a [crashEngine] whose every unit uses used bytes, and that leaves a memory limit to the
// supervisor, as the native engine does.
type memoryEngine struct {
	*crashEngine

	used uint64
}

func (memoryEngine) Limits(contract.RunKind) contract.LimitSupport {
	return contract.LimitSupport{Memory: contract.LimitWatched, CPU: contract.LimitNone}
}

func (e memoryEngine) Stats(_ context.Context, _ string, handles []contract.Handle) (map[int]contract.Stats, error) {
	out := map[int]contract.Stats{}
	for i := range handles {
		out[i] = contract.Stats{Memory: e.used}
	}

	return out, nil
}

func (memoryEngine) Capacity(context.Context, string) (contract.Capacity, error) {
	return contract.Capacity{}, nil
}

// A process that uses more memory than its limit is stopped and failed with an event that says how much it used;
// with a restart policy it starts again under the restart rules, and one under its limit is left alone.
func TestAProcessOverItsMemoryLimitIsStopped(t *testing.T) {
	t.Parallel()

	engine := memoryEngine{crashEngine: &crashEngine{up: map[string]bool{}, starts: map[string]int{}}, used: 200 << 20}

	c, tick := supervisedOn(t, engine, `
  api: {repo: booking-service, run: process, command: "true", limits: {memory: 100m}}
  worker:
    repo: booking-service
    run: process
    command: "true"
    limits: {memory: 100m}
    restart: {policy: on-failure, delay: 1ms}
  small: {repo: booking-service, run: process, command: "true", limits: {memory: 1g}}
`)

	look(t, tick, func() bool {
		return serviceOf(t, c, "api").Status == contract.UnitFailed && engine.startsOf("worker") > 1
	})

	if got := serviceOf(t, c, "small"); got.Status != contract.UnitRunning || engine.startsOf("small") != 1 {
		t.Errorf("small: %s after %d starts, want running after 1", got.Status, engine.startsOf("small"))
	}

	events, err := c.Events(t.Context(), -1, 100)
	if err != nil {
		t.Fatal(err)
	}

	for _, ev := range events {
		if ev.Type == contract.EventUnitFailed && ev.Unit == "api" &&
			strings.Contains(ev.Message, "api used 200MiB, over its memory limit of 100MiB") {
			return
		}
	}

	t.Errorf("no unit.failed event of api says it used 200MiB: %+v", events)
}
