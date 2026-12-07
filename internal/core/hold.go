package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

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

// lock takes the lock of row's workspace, waiting as [state.Lock] does; the caller releases the hold when done. A
// workspace that another command removed while this one waited is not held: the error says it is gone.
func (c *Core) lock(ctx context.Context, row db.Workspace) (hold, error) {
	locked, err := state.Lock(ctx, c.home, row.ID)
	if err != nil {
		return hold{}, err
	}

	release := c.letGo(row, locked)

	if err = c.stillThere(ctx, row); err != nil {
		release()

		return hold{}, err
	}

	return hold{row: row, release: release}, nil
}

// tryLock is [Core.lock] without waiting: false when another operation holds the workspace.
func (c *Core) tryLock(ctx context.Context, row db.Workspace) (hold, bool, error) {
	locked, ok, err := state.TryLock(c.home, row.ID)
	if err != nil || !ok {
		return hold{}, false, err
	}

	release := c.letGo(row, locked)

	if err = c.stillThere(ctx, row); err != nil {
		release()

		return hold{}, false, err
	}

	return hold{row: row, release: release}, true, nil
}

// letGo releases the lock of row, and deletes its file once row is gone, as after lo rm.
func (c *Core) letGo(row db.Workspace, unlock func()) func() {
	return func() {
		unlock()

		var e *contract.Error
		if err := c.stillThere(context.Background(), row); errors.As(err, &e) && e.Code == contract.NotFound {
			// A file that stays is what lo did before: it holds nothing, and the next command that takes it finds the
			// owner gone. The release has no one to tell.
			_ = state.RemoveLock(c.home, row.ID)
		}
	}
}

// stillThere says whether row's workspace or shared instance is still recorded, which a removal that held the lock
// first ends.
func (c *Core) stillThere(ctx context.Context, row db.Workspace) error {
	if strings.HasPrefix(row.ID, sharedPrefix) {
		instances, err := c.store.Q().ListSharedInstances(ctx)
		if err != nil {
			return fmt.Errorf("read shared instances: %w", err)
		}

		if !slices.ContainsFunc(instances, func(i db.SharedInstance) bool { return i.ID == row.ID }) {
			return contract.Errorf(contract.NotFound, "no shared instance %s", row.Name)
		}

		return nil
	}

	_, err := c.store.Q().GetWorkspaceByID(ctx, row.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return contract.Errorf(contract.NotFound, "no workspace %s", row.Name)
	}

	if err != nil {
		return fmt.Errorf("read workspace %s: %w", row.Name, err)
	}

	return nil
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
	h, ok, err := c.tryLock(ctx, row)
	if err != nil || !ok {
		return hold{}, false
	}

	if h.row, err = c.reconcileHeld(ctx, h); err != nil || h.row.Status == contract.StatusBroken {
		h.release()

		return hold{}, false
	}

	return h, true
}
