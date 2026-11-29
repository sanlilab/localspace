package core

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

const shortSHA = 7

// Set implements [contract.Core].
func (c *Core) Set(ctx context.Context, r contract.SetRequest) (contract.SetResult, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), r.Name)
	if err != nil {
		return contract.SetResult{}, err
	}

	unlock, err := state.Lock(ctx, c.home, row.ID)
	if err != nil {
		return contract.SetResult{}, err
	}
	defer unlock()

	l, err := c.load(ctx, row)
	if err != nil {
		return contract.SetResult{}, err
	}

	if row.Mode == contract.ModeWorktree {
		return contract.SetResult{}, contract.Errorf(contract.Invalid,
			"%s runs from its own worktree; check out another branch there instead", r.Name)
	}

	switched, err := c.resolveSwitch(ctx, l, r.Picks)
	if err != nil {
		return contract.SetResult{}, err
	}

	result := contract.SetResult{Warnings: []string{}}
	restart := map[string]string{} // service → switch action

	for _, sw := range switched {
		changed, warning, changeErr := c.compare(ctx, sw)
		if changeErr != nil {
			return contract.SetResult{}, changeErr
		}

		if warning != "" {
			result.Warnings = append(result.Warnings, warning)
		}

		for _, svc := range sw.services {
			if action := l.t.Services[svc].SwitchAction(changed); action != template.SwitchNone &&
				l.units[svc].Status == contract.UnitRunning {
				restart[svc] = action
			}
		}
	}

	replans, err := c.replan(ctx, l, switched, restart)
	if err != nil {
		return contract.SetResult{}, err
	}

	if err = c.replaceSources(ctx, l, switched, restart, replans, r.Force); err != nil {
		return contract.SetResult{}, err
	}

	ws, err := c.restartSwitched(ctx, l, restart)
	result.Workspace = ws

	return result, err
}

// repoSwitch is one repository moving from its recorded source to a new one.
type repoSwitch struct {
	old      db.Source
	next     contract.Source
	services []string
}

// resolveSwitch resolves the new source of every picked repository; every pick must be a repository the workspace
// runs itself.
func (c *Core) resolveSwitch(ctx context.Context, l *loaded, picks map[string]string) ([]repoSwitch, error) {
	if len(picks) == 0 {
		return nil, contract.Errorf(contract.Invalid, "name what to switch: service=ref or repo=ref")
	}

	repos := map[string]bool{}

	for key := range picks {
		repo := key
		if s, isService := l.t.Services[key]; isService {
			repo = s.Repo
		}

		repos[repo] = true
	}

	services := lo.FilterMapToSlice(l.t.Services, func(name string, s template.Service) (string, bool) {
		return name, repos[s.Repo]
	})

	resolved, err := source.Resolve(ctx, subset(l.t, services, nil), picks, "")
	if err != nil {
		return nil, err
	}

	var out []repoSwitch

	for _, next := range resolved {
		idx := slices.IndexFunc(l.sources, func(s db.Source) bool { return s.Repo == next.Repo })
		if idx < 0 {
			return nil, contract.Errorf(contract.Invalid,
				"repo %s runs in a shared instance here; lo new a workspace with %s=<ref> to work on it",
				next.Repo, next.Repo)
		}

		old := l.sources[idx]
		next.Services = sourceOf(old).Services
		out = append(out, repoSwitch{old: old, next: next, services: next.Services})
	}

	return out, nil
}

// compare lists what changed between the old and the new source, and warns when migrations differ.
func (c *Core) compare(ctx context.Context, sw repoSwitch) ([]string, string, error) {
	from := sw.old.CommitSha
	if sw.old.Path != "" && exists(sw.old.Path) {
		if head, err := source.Head(ctx, sw.old.Path); err == nil {
			from = head
		}
	}

	changed, err := source.Changed(ctx, sw.old.RepoDir, from, sw.next.Commit)
	if err != nil {
		return nil, "", err
	}

	if !source.TouchesMigrations(changed) {
		return changed, "", nil
	}

	return changed, fmt.Sprintf("%s: migrations differ between %.*s and %.*s; lo db reset may be needed",
		sw.old.Repo, shortSHA, from, shortSHA, sw.next.Commit), nil
}

// replan fixes again how the switched services run, from their new sources; one that keeps running
// through the switch keeps its plan until it next starts from a switch.
func (c *Core) replan(
	ctx context.Context,
	l *loaded,
	switched []repoSwitch,
	restart map[string]string,
) (map[string]db.InsertUnitParams, error) {
	pins := make(map[contract.RunKind][2]string)
	out := map[string]db.InsertUnitParams{}

	for _, sw := range switched {
		files := sourceFiles(ctx, l.base, []contract.Source{sw.next})

		for _, svc := range sw.services {
			if _, restarts := restart[svc]; l.units[svc].Status == contract.UnitRunning && !restarts {
				continue
			}

			p, err := c.planService(ctx, pins, svc, l.base.Services[svc], files(svc))
			if err != nil {
				return nil, err
			}

			out[svc] = p
		}
	}

	return out, nil
}

// replaceSources stops the services that will restart, removes the old owned worktrees, and records the new
// sources and how their services now run, refusing first when an owned worktree holds unsaved work.
func (c *Core) replaceSources(
	ctx context.Context,
	l *loaded,
	switched []repoSwitch,
	restart map[string]string,
	replans map[string]db.InsertUnitParams,
	force bool,
) error {
	if !force {
		if err := refuseUnsaved(ctx, switched); err != nil {
			return err
		}
	}

	for _, svc := range slices.Sorted(maps.Keys(restart)) {
		if err := c.stopUnit(ctx, l.row, l.units[svc]); err != nil {
			return err
		}
	}

	for _, sw := range switched {
		if sw.old.Owned != 0 && sw.old.Path != "" {
			if err := source.RemoveWorktree(ctx, sw.old.RepoDir, sw.old.Path, force); err != nil {
				return err
			}
		}

		n := sw.next
		if err := c.change(ctx, nil, l.row.ID, contract.EventSourceMaterialized, n.Repo,
			fmt.Sprintf("%s switched to %s", n.Repo, n.Ref), func(q *db.Queries) error {
				if err := q.ReplaceSource(ctx, db.ReplaceSourceParams{
					Ref: n.Ref, ChosenBy: string(n.ChosenBy), Location: string(n.Location), Worktree: n.Worktree,
					CommitSha: n.Commit, Owner: l.row.ID, Repo: n.Repo,
				}); err != nil {
					return fmt.Errorf("record source %s: %w", n.Repo, err)
				}

				return setRuns(ctx, q, l.row.ID, sw.services, replans)
			}); err != nil {
			return err
		}
	}

	return nil
}

// refuseUnsaved refuses a switch while an owned worktree it would remove holds unsaved work.
func refuseUnsaved(ctx context.Context, switched []repoSwitch) error {
	for _, sw := range switched {
		if sw.old.Owned == 0 || sw.old.Path == "" || !exists(sw.old.Path) {
			continue
		}

		unsaved, err := source.Unsaved(ctx, sw.old.Path)
		if err != nil {
			return err
		}

		if len(unsaved) > 0 {
			return contract.Errorf(contract.Conflict,
				"%s has work that is not saved anywhere else; commit and push it, or use --force: %v",
				sw.old.Path, unsaved)
		}
	}

	return nil
}

// setRuns records the new plans of services.
func setRuns(
	ctx context.Context,
	q *db.Queries,
	owner string,
	services []string,
	plans map[string]db.InsertUnitParams,
) error {
	for _, svc := range services {
		p, ok := plans[svc]
		if !ok {
			continue
		}

		if err := q.SetUnitRun(ctx, db.SetUnitRunParams{
			Run: p.Run, Engine: p.Engine, Endpoint: p.Endpoint, Command: p.Command, Setup: p.Setup,
			Framework: p.Framework, Owner: owner, Name: svc,
		}); err != nil {
			return fmt.Errorf("record how %s runs: %w", svc, err)
		}
	}

	return nil
}

// restartSwitched materializes the new sources and starts again the services that ran from the old ones.
func (c *Core) restartSwitched(ctx context.Context, l *loaded, restart map[string]string) (contract.Workspace, error) {
	ru := &run{l: l, emit: func(contract.Event) {}, causes: map[string]error{}, noCache: map[string]bool{}}

	var err error
	if ru.paths, err = c.materialize(ctx, l.row.ID, l.row.Slug, ru.emit); err != nil {
		return contract.Workspace{}, err
	}

	if err = c.refresh(ctx, l); err != nil {
		return contract.Workspace{}, err
	}

	for svc, action := range restart {
		ru.noCache[svc] = action == template.SwitchRebuild
	}

	for _, svc := range order(l.t, slices.Collect(maps.Keys(restart))) {
		c.startService(ctx, ru, svc)
	}

	if err = c.applyRoutes(ctx); err != nil {
		return contract.Workspace{}, err
	}

	if len(restart) > 0 {
		return c.settle(ctx, l)
	}

	return c.Get(ctx, l.row.Name)
}
