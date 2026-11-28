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

// reconcileHeld is [Core.reconcile] for a caller that already holds the workspace's lock.
func (c *Core) reconcileHeld(ctx context.Context, row db.Workspace) (db.Workspace, error) {
	if row.Status == contract.StatusStarting {
		return row, nil // an up is running; its own records are current
	}

	sources, err := c.store.Q().ListSources(ctx, row.ID)
	if err != nil {
		return row, fmt.Errorf("read sources: %w", err)
	}

	var gone, goneServices []string

	for _, s := range sources {
		if s.Path != "" && !exists(s.Path) {
			gone = append(gone, s.Path)
			goneServices = append(goneServices, strings.Split(s.Services, servicesJoinSep)...)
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
	case row.Status == contract.StatusUp || row.Status == contract.StatusPartial:
		err = c.runningStatus(ctx, row)
	}

	if err != nil {
		return row, err
	}

	return c.store.Q().GetWorkspaceByID(ctx, row.ID)
}

// refreshUnit records a running unit that its engine says stopped as exited or missing. A unit reading stopping or
// restarting is one whose stop or restart ended without settling it (the process was killed), as only the holder of
// the workspace's lock records those; it reads what its engine says now.
func (c *Core) refreshUnit(ctx context.Context, row db.Workspace, u db.Unit) {
	h := handleOf(u)
	if h != nil && (u.Status == contract.UnitStopping || u.Status == contract.UnitRestarting) {
		c.settleInterrupted(ctx, row, u)

		return
	}

	if h == nil || (u.Status != contract.UnitRunning && u.Status != contract.UnitStarting) {
		return
	}

	engine, err := c.engine(u.Engine)
	if err != nil {
		return
	}

	status, err := engine.Status(ctx, c.engineUnit(row, u), h)
	if err != nil || status == contract.UnitRunning {
		return
	}

	_ = c.change(ctx, nil, u.Owner, contract.EventUnitExited, u.Name, u.Name+" is "+status,
		func(q *db.Queries) error {
			return q.SetUnitStatus(ctx, db.SetUnitStatusParams{Status: status, Owner: u.Owner, Name: u.Name})
		})
}

// runningStatus turns an up workspace partial when one of its units stopped, and down when none runs.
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

	switch {
	case runningCount == 0:
		status = contract.StatusDown
	case stopped > 0:
		status = contract.StatusPartial
	}

	if status == row.Status {
		return nil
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
