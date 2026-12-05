package core

import (
	"context"
	"fmt"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

// oneshotPoll is how often a start asks whether a oneshot service still runs.
const oneshotPoll = 250 * time.Millisecond

// awaitOneshot waits until oneshot unit u, started as h, exits: done when it exits 0, an error that fails it
// otherwise. Its log stays with its container.
func (c *Core) awaitOneshot(
	ctx context.Context,
	ru *run,
	engine contract.Engine,
	u contract.Unit,
	h contract.Handle,
) error {
	exiter, ok := engine.(contract.Exiter)
	if !ok {
		return contract.Errorf(
			contract.Invalid,
			"%s is a oneshot, which its engine cannot run: it reports no exit code",
			u.Name,
		)
	}

	tick := time.NewTicker(oneshotPoll)
	defer tick.Stop()

	for {
		status, err := engine.Status(ctx, u, h)
		if err != nil {
			return err
		}

		if status != contract.UnitRunning {
			break
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("%s: %w", u.Name, ctx.Err())
		case <-tick.C:
		}
	}

	code, err := exiter.ExitCode(ctx, u, h)
	if err != nil {
		return err
	}

	if code != 0 {
		return contract.Errorf(contract.Unavailable, "%s exited with %d; lo logs shows its output", u.Name, code)
	}

	return c.setUnitStatus(ctx, ru.emit, ru.l.units[u.Name], contract.UnitDone, contract.EventUnitReady,
		u.Name+" is done")
}
