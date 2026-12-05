package core

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// reconcile brings a workspace's state in line with the machine before it is read: units whose engine says they no
// longer run are recorded so, and a workspace whose source checkout disappeared has that source's services stopped
// and is marked broken. It returns the refreshed row.
//
// A workspace another operation holds (lo up, down, set, rm) is returned as recorded: that operation keeps its
// records current, and a unit it has just stopped would otherwise be recorded here as exited, which reads as a crash.
func (c *Core) reconcile(ctx context.Context, row db.Workspace) (db.Workspace, error) {
	unlock, ok, err := state.TryLock(c.home, row.ID)
	if err != nil {
		return row, err
	}

	if !ok {
		return row, nil
	}
	defer unlock()

	return c.reconcileHeld(ctx, row)
}

// reconcileHeld is [Core.reconcile] for a caller that already holds the workspace's lock. Holding it, no other
// operation runs on the workspace, so a status only a running operation records (a starting workspace; a starting,
// stopping or restarting unit) is one a killed lo left, and reads what the engine says now.
func (c *Core) reconcileHeld(ctx context.Context, row db.Workspace) (db.Workspace, error) {
	if strings.HasPrefix(row.ID, sharedPrefix) {
		return row, c.reconcileSharedHeld(ctx, row)
	}

	sources, err := c.store.Q().ListSources(ctx, row.ID)
	if err != nil {
		return row, fmt.Errorf("read sources: %w", err)
	}

	var gone, goneServices []string

	for _, s := range sources {
		if s.Path != "" && !exists(s.Path) {
			gone = append(gone, s.Path)
			goneServices = append(goneServices, servicesOf(s)...)
		}
	}

	units, err := c.store.Q().ListUnits(ctx, row.ID)
	if err != nil {
		return row, fmt.Errorf("read units: %w", err)
	}

	for _, u := range units {
		if slices.Contains(goneServices, u.Name) {
			if err = c.stopUnit(ctx, row, u); err != nil {
				return row, err
			}

			continue
		}

		c.refreshUnit(ctx, row, u)
	}

	switch {
	case len(gone) > 0 && row.Status != contract.StatusBroken:
		err = c.change(ctx, nil, row.ID, contract.EventWorkspaceBroken, "",
			"worktree "+strings.Join(gone, ", ")+" is gone", func(q *db.Queries) error {
				_, setErr := q.SetWorkspaceStatus(ctx, db.SetWorkspaceStatusParams{
					Status: contract.StatusBroken, UpdatedAt: now(), ID: row.ID,
				})

				return setErr
			})
	case len(gone) == 0 && row.Status == contract.StatusBroken:
		err = c.downStatus(ctx, row.ID)
	case row.Status == contract.StatusUp || row.Status == contract.StatusPartial ||
		row.Status == contract.StatusStarting:
		err = c.runningStatus(ctx, row)
	}

	if err != nil {
		return row, err
	}

	return c.store.Q().GetWorkspaceByID(ctx, row.ID)
}

// reconcileSharedHeld is [Core.reconcileHeld] for a shared instance, which has no broken state: its units are read
// as a workspace's are, and its status follows them.
func (c *Core) reconcileSharedHeld(ctx context.Context, row db.Workspace) error {
	units, err := c.store.Q().ListUnits(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("read units: %w", err)
	}

	for _, u := range units {
		c.refreshUnit(ctx, row, u)
	}

	switch row.Status {
	case contract.StatusUp, contract.StatusPartial, contract.StatusStarting:
		return c.runningStatus(ctx, row)
	}

	return nil
}

// refreshUnit records a running unit that its engine says stopped as exited or missing, and settles a unit a killed
// lo left starting, stopping or restarting.
func (c *Core) refreshUnit(ctx context.Context, row db.Workspace, u db.Unit) {
	h := handleOf(u)
	if h == nil {
		return
	}

	switch u.Status {
	case contract.UnitStopping, contract.UnitRestarting:
		c.settleInterrupted(ctx, row, u)

		return
	case contract.UnitRunning, contract.UnitStarting:
	default:
		return
	}

	engine, err := c.engine(u.Engine)
	if err != nil {
		return
	}

	status, err := engine.Status(ctx, c.engineUnit(row, u), h)
	if err != nil {
		return
	}

	if status == contract.UnitRunning {
		if u.Status == contract.UnitStarting {
			c.recordRunning(ctx, u)
		}

		return
	}

	_ = c.setUnitStatus(ctx, nil, u, status, contract.EventUnitExited, u.Name+" is "+status)
}

// runningStatus turns an up workspace partial when one of its units stopped, and down when none runs; a starting
// one, whose up was killed, reads as up would have settled it.
func (c *Core) runningStatus(ctx context.Context, row db.Workspace) error {
	units, err := c.store.Q().ListUnits(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("read units: %w", err)
	}

	runningCount, stopped := 0, 0

	for _, u := range units {
		switch u.Status {
		case contract.UnitRunning, contract.UnitStarting:
			runningCount++
		case contract.UnitExited, contract.UnitMissing, contract.UnitFailed:
			stopped++
		}
	}

	status := row.Status
	if status == contract.StatusStarting {
		status = contract.StatusUp
	}

	switch {
	case runningCount == 0:
		status = contract.StatusDown
	case stopped > 0:
		status = contract.StatusPartial
	}

	if status == row.Status {
		return nil
	}

	if strings.HasPrefix(row.ID, sharedPrefix) {
		return c.recordSharedStatus(ctx, row.ID, status)
	}

	return c.setStatus(ctx, row.ID, status)
}

// brokenError names the gone checkout of a broken workspace and what to do about it.
func (c *Core) brokenError(ctx context.Context, row db.Workspace) error {
	sources, err := c.store.Q().ListSources(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("read sources: %w", err)
	}

	for _, s := range sources {
		if s.Path != "" && !exists(s.Path) {
			return contract.Errorf(contract.Conflict, "worktree %s is gone; lo set %s %s=<ref> or lo rm %s",
				s.Path, row.Name, s.Repo, row.Name)
		}
	}

	return contract.Errorf(contract.Conflict, "workspace %s is broken", row.Name)
}
