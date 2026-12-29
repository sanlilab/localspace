package core

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// UpContext implements [contract.Core].
func (c *Core) UpContext(ctx context.Context, devContext string, r contract.UpRequest) ([]contract.UpResult, error) {
	rows, err := c.contextRows(ctx, devContext)
	if err != nil {
		return nil, err
	}

	// A check alone starts nothing, so none of them reaches another one that does not run.
	if !r.Check {
		ctx = withTogether(ctx, workspaceNames(rows))
	}

	r.Progress = naming(rows, r.Progress)

	out, err := c.checkContextStart(ctx, rows, r)
	if err != nil || r.Check {
		return out, err
	}

	names, err := c.startOrder(ctx, rows)
	if err != nil {
		return nil, err
	}

	for i, name := range names {
		r.Name = name

		turn := context.WithValue(ctx, laterKey{}, names[i+1:])
		if out[i], err = c.upWith(turn, r, startOptions{checked: true}); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}

	return c.withViews(ctx, names, out)
}

// withViews is out, what a call did with the workspaces called names one after the other, with how they are now: a
// workspace can read one that started after it.
func (c *Core) withViews(ctx context.Context, names []string, out []contract.UpResult) ([]contract.UpResult, error) {
	list, err := c.getAll(ctx, names)
	if err != nil {
		return nil, err
	}

	for i, ws := range list {
		out[i].Workspace = ws
	}

	return out, nil
}

// RestartContext implements [contract.Core].
func (c *Core) RestartContext(
	ctx context.Context,
	devContext string,
	changed bool,
	progress func(contract.Event),
) ([]contract.UpResult, error) {
	rows, err := c.contextRows(ctx, devContext)
	if err != nil {
		return nil, err
	}

	progress = naming(rows, progress)
	restart := func(ctx context.Context, name string) (contract.UpResult, error) {
		return c.RestartChanged(ctx, name, progress)
	}

	// All of them start again, so one reaches another as it does in a start of the context. A restart of what changed
	// leaves the stopped ones stopped, and a service that reads one of those must keep running.
	if !changed {
		ctx = withTogether(ctx, workspaceNames(rows))
		restart = func(ctx context.Context, name string) (contract.UpResult, error) {
			return c.Restart(ctx, contract.UpRequest{Name: name, Progress: progress})
		}

		if _, err = c.checkContextStart(ctx, rows, contract.UpRequest{Anyway: true}); err != nil {
			return nil, err
		}
	}

	names, err := c.startOrder(ctx, rows)
	if err != nil {
		return nil, err
	}

	out := make([]contract.UpResult, len(names))

	for i, name := range names {
		turn := context.WithValue(ctx, laterKey{}, names[i+1:])
		if out[i], err = restart(turn, name); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}

	return c.withViews(ctx, names, out)
}

// checkContextStart checks the start of each of rows, so that a refusal comes before the first one starts. It also
// gives each unit its port, which a workspace needs to read the address of one that starts after it.
func (c *Core) checkContextStart(
	ctx context.Context,
	rows []db.Workspace,
	r contract.UpRequest,
) ([]contract.UpResult, error) {
	if err := c.approveContextStart(ctx, rows, r); err != nil {
		return nil, err
	}

	r.Check, r.Anyway = true, true

	var errs []error

	out := make([]contract.UpResult, len(rows))

	for i, row := range rows {
		r.Name = row.Name

		var err error
		if out[i], err = c.Up(ctx, r); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", row.Name, err))
		}
	}

	return out, errors.Join(errs...)
}

// approveContextStart asks what a start asks once for all of rows: about the domains of their templates, and about the
// memory and disk that they take together. A yes about one of them must not pass for a yes about the next.
func (c *Core) approveContextStart(ctx context.Context, rows []db.Workspace, r contract.UpRequest) error {
	var sum contract.StartNeed

	templates := map[string]template.Template{}

	for _, row := range rows {
		l, err := c.load(ctx, row)
		if err != nil {
			return err
		}

		templates[row.Template] = l.base

		services, resources, err := selection(l.t, nil)
		if err != nil {
			return err
		}

		need, err := c.startNeed(ctx, l, nil, services, resources)
		if err != nil {
			return err
		}

		sum.Memory, sum.Disk = sum.Memory+need.Memory, sum.Disk+need.Disk
		// One that takes nothing does not read what is free.
		sum.MemoryFree, sum.DiskFree = max(sum.MemoryFree, need.MemoryFree), max(sum.DiskFree, need.DiskFree)
	}

	if err := c.approveDomains(templates, r.AllowDomains); err != nil {
		return err
	}

	sum.Workspace = strings.Join(workspaceNames(rows), " and ")
	sum.Template = strings.Join(slices.Sorted(maps.Keys(templates)), " and ")

	if sum = judged(sum, "context "+rows[0].Context); sum.Short && !r.Anyway {
		return contract.Errorf(contract.Conflict, "%w", &contract.ShortError{Need: sum})
	}

	return nil
}

// naming is tell for a start of rows: it puts the name of the workspace before that of the unit, as two workspaces can
// have a unit of the same name. A shared instance is of none of them.
func naming(rows []db.Workspace, tell func(contract.Event)) func(contract.Event) {
	if tell == nil {
		return nil
	}

	names := lo.SliceToMap(rows, func(row db.Workspace) (string, string) { return row.ID, row.Name })

	return func(ev contract.Event) {
		if name, found := names[ev.Owner]; found {
			ev.Unit = name + "/" + ev.Unit
		}

		tell(ev)
	}
}

// startOrder are the names of rows, each after those of the workspaces that it reads.
func (c *Core) startOrder(ctx context.Context, rows []db.Workspace) ([]string, error) {
	reads, waits := map[string][]string{}, map[string][]string{}

	for _, row := range rows {
		l, err := c.load(ctx, row)
		if err != nil {
			return nil, err
		}

		services := ownServices(l, nil)

		for _, part := range partsRead(l.t, services) {
			k := l.remotes[part].link
			if k == nil {
				continue
			}

			reads[row.Name] = append(reads[row.Name], k.row.Name)

			if waitFor(l.t, services, part) {
				waits[row.Name] = append(waits[row.Name], k.row.Name)
			}
		}
	}

	return readersLast(workspaceNames(rows), reads, waits), nil
}

// readersLast sorts names so that each comes after those that it reads. Of two that read each other, also through
// others, one comes after the other only when it waits for it.
func readersLast(names []string, reads, waits map[string][]string) []string {
	return sortAfter(names, lo.MapValues(reads, func(others []string, name string) []string {
		return lo.Filter(others, func(other string, _ int) bool {
			return slices.Contains(waits[name], other) || !leads(reads, other, name, map[string]bool{})
		})
	}))
}

// leads reports whether from reads to, itself or through others. seen are those that it looked at.
func leads(reads map[string][]string, from, to string, seen map[string]bool) bool {
	seen[from] = true

	return slices.ContainsFunc(reads[from], func(next string) bool {
		return next == to || !seen[next] && leads(reads, next, to, seen)
	})
}

// DownContext implements [contract.Core].
func (c *Core) DownContext(ctx context.Context, devContext string, force bool) ([]contract.Workspace, error) {
	rows, err := c.contextRows(ctx, devContext)
	if err != nil {
		return nil, err
	}

	names := workspaceNames(rows)
	ctx = withTogether(ctx, names)

	// Down checks this too, but a refusal of the second workspace must come before the first one stops.
	if !force {
		for _, row := range rows {
			if err = c.checkUsers(ctx, row, nil); err != nil {
				return nil, err
			}
		}
	}

	var errs []error

	for _, name := range names {
		if _, err = c.Down(ctx, name, nil, force); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	// The first one still showed the others as running when it stopped.
	return c.getAll(ctx, names)
}

// contextRows are the workspaces of a development context, by name. It refuses a context that has none.
func (c *Core) contextRows(ctx context.Context, devContext string) ([]db.Workspace, error) {
	rows, err := c.inContext(ctx, devContext)
	if err == nil && len(rows) == 0 {
		err = contract.Errorf(contract.NotFound, "no workspace in context %q", devContext)
	}

	return rows, err
}

// inContext are the workspaces of a development context, by name. An empty context has none: most workspaces have no
// context.
func (c *Core) inContext(ctx context.Context, devContext string) ([]db.Workspace, error) {
	if devContext == "" {
		return nil, nil
	}

	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("read workspaces: %w", err)
	}

	return lo.Filter(rows, func(row db.Workspace, _ int) bool { return row.Context == devContext }), nil
}
