package core

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/loghistory"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// maxLogLine is the longest log line read back from a kept run; longer lines are cut there.
const maxLogLine = 1 << 20

// history is where earlier runs' logs are kept.
func (c *Core) history() loghistory.Store {
	return loghistory.Store{Root: c.logsRoot(), Keep: c.settings.Logs.Keep}
}

// newRun keeps the log of a unit's previous run, when history is on, and records that a new run starts now. It runs
// just before the unit starts again: the old container still holds its log, a process's log file still holds the
// old run's lines.
func (c *Core) newRun(
	ctx context.Context,
	row db.Workspace,
	unit db.Unit,
	engine contract.Engine,
	u contract.Unit,
	h contract.Handle,
) {
	now := time.Now().UTC()

	if c.settings.Logs.KeepsHistory() && h != nil {
		started, err := time.Parse(time.RFC3339, unit.StartedAt)
		if err != nil {
			started = now.Add(-time.Second) // a run from before start times were recorded
		}

		// A log that cannot be read is lost with its run; it never keeps the new one from starting.
		_ = c.history().Archive(row.Slug, unit.Name, started, func(w io.Writer) error {
			return engine.Logs(ctx, u, h, false, w)
		})

		// A process appends to its log file; the new run starts a fresh one.
		if u.LogFile != "" {
			_ = os.Truncate(u.LogFile, 0)
		}
	}

	_ = c.store.Q().SetUnitStartedAt(ctx, db.SetUnitStartedAtParams{
		StartedAt: now.Format(time.RFC3339), Owner: row.ID, Name: unit.Name,
	})
}

// unitRow is a workspace and one of its own units, refusing a name the workspace does not run itself.
func (c *Core) unitRow(ctx context.Context, name, unit string) (db.Workspace, db.Unit, error) {
	q := c.store.Q()

	row, err := c.workspaceRow(ctx, q, name)
	if err != nil {
		return row, db.Unit{}, err
	}

	u, err := q.GetUnit(ctx, db.GetUnitParams{Owner: row.ID, Name: unit})
	if errors.Is(err, sql.ErrNoRows) {
		return row, u, contract.Errorf(contract.NotFound, "workspace %s runs no unit %s itself", name, unit)
	}

	if err != nil {
		return row, u, fmt.Errorf("read unit %s: %w", unit, err)
	}

	return row, u, nil
}

// LogRuns implements [contract.Core].
func (c *Core) LogRuns(ctx context.Context, name, unit string) ([]contract.LogRun, error) {
	row, u, err := c.unitRow(ctx, name, unit)
	if err != nil {
		return nil, err
	}

	return c.history().List(row.Slug, u.Name)
}

// LogRun implements [contract.Core].
func (c *Core) LogRun(ctx context.Context, name, unit, id string, emit func(contract.LogLine) error) error {
	row, u, err := c.unitRow(ctx, name, unit)
	if err != nil {
		return err
	}

	f, err := c.history().Open(row.Slug, u.Name, id)
	if err != nil {
		return err
	}

	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxLogLine)

	for scanner.Scan() {
		if ctx.Err() != nil {
			return fmt.Errorf("read run %s: %w", id, ctx.Err())
		}

		// Runs of a container with a TTY end lines with \r\n, as live lines do (see lineWriter).
		if err = emit(contract.LogLine{Unit: u.Name, Line: strings.TrimSuffix(scanner.Text(), "\r")}); err != nil {
			return err
		}
	}

	if err = scanner.Err(); err != nil {
		return fmt.Errorf("read run %s of %s: %w", id, unit, err)
	}

	return nil
}

// RemoveLogRuns implements [contract.Core].
func (c *Core) RemoveLogRuns(ctx context.Context, name, unit string, ids []string) (int, error) {
	row, u, err := c.unitRow(ctx, name, unit)
	if err != nil {
		return 0, err
	}

	return c.history().Remove(row.Slug, u.Name, ids)
}

// startedAt is when a unit's current run started, zero when unknown.
func startedAt(u db.Unit) time.Time {
	t, _ := time.Parse(time.RFC3339, u.StartedAt)

	return t
}
