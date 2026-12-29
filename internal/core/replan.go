package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// syncPlans plans again, from the template and sources as they are now, the services names of ru's workspace, so a
// template edit reaches a workspace made before it. A service that is not running records the new plan, which its
// next start uses. A service that runs keeps its plan until it restarts; it gets a warning when it started with other values.
// It runs after materialize, so it reads the sources as they are now.
func (c *Core) syncPlans(ctx context.Context, ru *run, names []string) error {
	l := ru.l
	files := stateFiles(ctx, l.base, l.sources)
	changed := false

	for _, name := range names {
		u, ok := l.units[name]
		s, inTemplate := l.base.Services[name]
		fsys := files(name)

		// Without its source a service cannot be planned: it keeps what it has.
		if !ok || u.Kind != kindService || !inTemplate || (s.FromSource() && fsys == nil) {
			continue
		}

		applied, err := c.syncPlan(ctx, ru, u, s, fsys)
		if err != nil {
			return err
		}

		changed = changed || applied
	}

	if !changed {
		return nil
	}

	return c.refresh(ctx, l)
}

// syncPlan plans unit u again from its service s and the files of its source, and reports whether it recorded a
// new plan. A unit that runs keeps its plan, with a warning when it started with other values than the template gives.
func (c *Core) syncPlan(ctx context.Context, ru *run, u db.Unit, s template.Service, fsys fs.FS) (bool, error) {
	if c.unitRuns(ctx, ru.l.row, u) {
		// A restart cannot apply a part that has no source now, and keepsRunning warns about it.
		changes := lo.Reject(c.changesOf(ctx, ru.l, u), func(ch contract.Change, _ int) bool {
			part, external := strings.CutPrefix(ch.Field, "external.")

			return external && ru.l.remotes[part].problem != ""
		})
		if len(changes) > 0 {
			ru.warnings = append(ru.warnings, staleWarning(ru.l, u.Name, changes))
		}

		return false, nil
	}

	// A service keeps its engine unless the template changes how it runs, and keeps the run discovery chose,
	// which changes only with its source through lo set.
	if s.Run == "" {
		s.Run = u.Run
	}

	pins := make(map[contract.RunKind][2]string)
	pins[contract.RunKind(u.Run)] = [2]string{u.Engine, u.Endpoint}

	plan, err := c.planService(ctx, pins, u.Name, s, fsys)
	// A template the source does not fit, such as run: container without a Dockerfile, leaves the earlier plan
	// in place rather than stopping the whole start.
	if err != nil {
		if _, refused := errors.AsType[*contract.Error](err); !refused {
			return false, err
		}

		ru.warnings = append(ru.warnings, fmt.Sprintf("%s keeps its earlier command and setup: %v", u.Name, err))

		return false, nil
	}

	if samePlan(u, plan, true) {
		return false, nil
	}

	return true, c.applyPlan(ctx, ru, u, plan)
}

// samePlan reports whether unit u records plan p; the framework counts when withFramework is set.
func samePlan(u db.Unit, p db.InsertUnitParams, withFramework bool) bool {
	return u.Run == p.Run && u.Command == p.Command && u.Setup == p.Setup &&
		(!withFramework || u.Framework == p.Framework)
}

// unitRuns reports whether unit u of row runs now, by its engine.
func (c *Core) unitRuns(ctx context.Context, row db.Workspace, u db.Unit) bool {
	engine, err := c.engine(u.Engine)

	return err == nil && running(ctx, engine, c.engineUnit(row, u), handleOf(u))
}

// staleWarning says a service that runs started with other values than its template gives it now, by field.
func staleWarning(l *loaded, name string, changes []contract.Change) string {
	fields := contract.ChangedFields(changes)

	if l.instance != nil {
		return fmt.Sprintf("%s/%s runs with other values than its template gives it now: %s", l.row.Name, name, fields)
	}

	return fmt.Sprintf(
		"%s runs with other values than its template gives it now: %s; lo restart %s --service %s applies them",
		name, fields, l.row.Name, name)
}

// applyPlan records plan p as how the stopped unit u runs. A framework that changed alone is recorded quietly. When
// the run kind changes, what the old engine kept of the unit goes first, and the unit forgets its handle.
func (c *Core) applyPlan(ctx context.Context, ru *run, u db.Unit, p db.InsertUnitParams) error {
	l := ru.l
	plans := map[string]db.InsertUnitParams{u.Name: p}

	if samePlan(u, p, false) {
		return c.store.Tx(ctx, func(q *db.Queries) error { return setRuns(ctx, q, l.row.ID, []string{u.Name}, plans) })
	}

	kindChanged := u.Run != p.Run
	msg := u.Name + " now runs with the command and setup of its template"

	if kindChanged {
		if err := c.dropRun(ctx, l, u); err != nil {
			return err
		}

		msg = fmt.Sprintf("%s now runs as a %s, as its template says", u.Name, p.Run)
	}

	return c.change(ctx, ru.emit, l.row.ID, contract.EventUnitStarting, u.Name, msg, func(q *db.Queries) error {
		if err := setRuns(ctx, q, l.row.ID, []string{u.Name}, plans); err != nil {
			return err
		}

		if !kindChanged {
			return nil
		}

		return q.SetUnitHandle(ctx, db.SetUnitHandleParams{Owner: l.row.ID, Name: u.Name})
	})
}

// dropRun removes what the engine of unit u kept of its last run, which a stop leaves: a container.
func (c *Core) dropRun(ctx context.Context, l *loaded, u db.Unit) error {
	h := handleOf(u)
	if h == nil {
		return nil
	}

	engine, err := c.engine(u.Engine)
	if err != nil {
		return err
	}

	return engine.Remove(ctx, c.engineUnit(l.row, u), h)
}
