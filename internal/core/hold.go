package core

import (
	"context"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// hold is a workspace, or a shared instance in the shape of one (see [sharedRow]), under its lock. Only [Core.lock]
// and [Core.tryLock] make one, so a function that takes a hold runs while no other lo command changes the units of
// what it holds.
type hold struct {
	row     db.Workspace
	release func()
}

// lock takes the lock of row's workspace, waiting as [state.Lock] does; the caller releases the hold when done.
func (c *Core) lock(ctx context.Context, row db.Workspace) (hold, error) {
	release, err := state.Lock(ctx, c.home, row.ID)
	if err != nil {
		return hold{}, err
	}

	return hold{row: row, release: release}, nil
}

// tryLock is [Core.lock] without waiting: false when another operation holds the workspace.
func (c *Core) tryLock(row db.Workspace) (hold, bool, error) {
	release, ok, err := state.TryLock(c.home, row.ID)
	if err != nil || !ok {
		return hold{}, false, err
	}

	return hold{row: row, release: release}, true, nil
}

// hold takes the lock of workspace name and brings its records in line with the machine, refusing a broken one; the
// caller releases the hold when done.
func (c *Core) hold(ctx context.Context, name string) (hold, error) {
	row, err := c.workspaceRow(ctx, name)
	if err != nil {
		return hold{}, err
	}

	h, err := c.lock(ctx, row)
	if err != nil {
		return hold{}, err
	}

	if h.row, err = c.reconcileHeld(ctx, h); err != nil {
		h.release()

		return hold{}, err
	}

	if h.row.Status == contract.StatusBroken {
		h.release()

		return hold{}, c.brokenError(ctx, h.row)
	}

	return h, nil
}

// tryHold takes the workspace of row and brings it in line with the machine; false when another operation holds
// it, which leaves what the caller would do to the next look.
func (c *Core) tryHold(ctx context.Context, row db.Workspace) (hold, bool) {
	h, ok, err := c.tryLock(row)
	if err != nil || !ok {
		return hold{}, false
	}

	if h.row, err = c.reconcileHeld(ctx, h); err != nil || h.row.Status == contract.StatusBroken {
		h.release()

		return hold{}, false
	}

	return h, true
}
