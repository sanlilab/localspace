package core

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

const shortSHA = 7

// Set implements [contract.Core].
func (c *Core) Set(ctx context.Context, r contract.SetRequest) (contract.SetResult, error) {
	row, err := c.workspaceRow(ctx, r.Name)
	if err != nil {
		return contract.SetResult{}, err
	}

	h, err := c.lock(ctx, row)
	if err != nil {
		return contract.SetResult{}, err
	}
	defer h.release()

	if r.Context != nil {
		if err = c.setContext(ctx, row, *r.Context); err != nil {
			return contract.SetResult{}, err
		}

		row.Context = *r.Context

		if len(r.Picks) == 0 && len(r.Attrs) == 0 {
			return c.contextResult(ctx, row)
		}
	}

	l, err := c.load(ctx, row)
	if err != nil {
		return contract.SetResult{}, err
	}

	added, err := c.include(ctx, l, slices.Collect(maps.Keys(r.Picks)), r.Picks, r.Deps)
	if err != nil {
		return contract.SetResult{}, err
	}

	// What joined the workspace is listed at once, stopped.
	if len(added) > 0 {
		if err = c.syncUnits(ctx, l, l.withResources(added)); err != nil {
			return contract.SetResult{}, err
		}
	}

	if names := switchedOrRunning(l, r.Picks); len(names) > 0 {
		if err = c.placeGained(ctx, l, names, r.Picks); err != nil {
			return contract.SetResult{}, err
		}
	}

	return c.switchSources(ctx, c.lifecycle(h), l, r)
}

// switchedOrRunning are the services of l that picks names, by service or by repository, and those that run, which a
// switch can start again.
func switchedOrRunning(l *loaded, picks map[string]string) []string {
	return lo.Filter(slices.Sorted(maps.Keys(l.base.Services)), func(name string, _ int) bool {
		return lo.HasKey(picks, name) || lo.HasKey(picks, l.base.Services[name].Repo) ||
			l.units[name].Status == contract.UnitRunning
	})
}

// switchSources is lo set when it switches sources, or where a service, resource or external part runs, of the
// workspace that l holds; life tells the keepers of the units it stops.
func (c *Core) switchSources(
	ctx context.Context,
	life lifecycle,
	l *loaded,
	r contract.SetRequest,
) (contract.SetResult, error) {
	if len(r.Picks) == 0 && len(r.Attrs) == 0 {
		return contract.SetResult{}, contract.Errorf(contract.Invalid,
			"name what to switch: service=ref, repo=ref, service=remote:<name>, service=<url>, part=workspace:<name>, "+
				"part=auto, --attr, or --context")
	}

	names := slices.Concat(slices.Sorted(maps.Keys(r.Picks)), slices.Sorted(maps.Keys(r.Attrs)))
	if err := checkUsed(l.full, l.base, names); err != nil {
		return contract.SetResult{}, err
	}

	placed, err := splitPicks(l.base, r.Picks)
	if err != nil {
		return contract.SetResult{}, err
	}

	if l.row.Mode == contract.ModeWorktree && len(placed.refs) > 0 {
		return contract.SetResult{}, contract.Errorf(contract.Invalid,
			"%s runs from its own worktree; check out another branch there instead", r.Name)
	}

	if err = c.checkPins(ctx, l.row.Name, placed); err != nil {
		return contract.SetResult{}, err
	}

	moves, err := c.planMoves(ctx, l, placed, r.Attrs)
	if err != nil {
		return contract.SetResult{}, err
	}

	switched, err := c.resolveSwitch(ctx, l, placed.refs, moves.toLocal)
	if err != nil {
		return contract.SetResult{}, err
	}

	restart, warnings, err := c.compareSwitched(ctx, l, switched)
	if err != nil {
		return contract.SetResult{}, err
	}

	result := contract.SetResult{Warnings: warnings}

	moves.addRestarts(l, restart)

	replans, err := c.replan(ctx, l, switched, restart)
	if err != nil {
		return contract.SetResult{}, err
	}

	kept, err := c.replaceSources(ctx, life, l, switched, restart, replans, r.Force)
	if err != nil {
		return contract.SetResult{}, err
	}

	for _, k := range kept {
		result.Warnings = append(result.Warnings, k.String())
	}

	if err = c.applyMoves(ctx, life, l, moves); err != nil {
		return contract.SetResult{}, err
	}

	// What moved back to run here is listed at once, stopped, whether or not the workspace runs. A switch that failed
	// here is repaired by the next one, which finds nothing to move.
	if err = c.syncUnits(ctx, l, slices.Collect(maps.Keys(placed.local))); err != nil {
		return contract.SetResult{}, err
	}

	ws, err := c.restartSwitched(ctx, l, restart, moves.resources(l))
	result.Workspace = ws

	return result, err
}

// compareSwitched compares the old and the new source of each switched repository, and returns the running services
// that restart with the action each takes, and a warning for each repository whose migrations differ.
func (c *Core) compareSwitched(
	ctx context.Context,
	l *loaded,
	switched []repoSwitch,
) (map[string]string, []string, error) {
	restart := map[string]string{} // service → switch action
	warnings := []string{}

	for _, sw := range switched {
		if sw.old.Repo == "" {
			continue // a source that is new has no older one to compare with
		}

		changed, warning, err := c.compare(ctx, sw)
		if err != nil {
			return nil, nil, err
		}

		if warning != "" {
			warnings = append(warnings, warning)
		}

		for _, svc := range sw.services {
			if action := l.t.Services[svc].SwitchAction(changed); action != template.SwitchNone &&
				l.units[svc].Status == contract.UnitRunning {
				restart[svc] = action
			}
		}

		for svc, u := range l.units {
			_, restarts := restart[svc]
			uses := slices.Contains(l.base.PackageRepos([]string{svc}), sw.next.Repo)

			if uses && !restarts && len(changed) > 0 && u.Status == contract.UnitRunning {
				restart[svc] = template.SwitchRestart
			}
		}
	}

	return restart, warnings, nil
}

// repoSwitch is one repository moving from its recorded source to a new one.
type repoSwitch struct {
	old      db.Source
	next     contract.Source
	services []string
}

// resolveSwitch resolves the new source of every picked repository, and of every repository a service moves back to
// this machine from, which the workspace has no source of yet; every other pick must be a repository the workspace
// runs itself. adding are the services that move back to run here.
func (c *Core) resolveSwitch(
	ctx context.Context,
	l *loaded,
	picks map[string]string,
	adding []string,
) ([]repoSwitch, error) {
	repos := map[string]bool{}

	for key := range picks {
		repo := key
		if s, isService := l.t.Services[key]; isService {
			repo = s.Repo
		}

		repos[repo] = true
	}

	for _, svc := range adding {
		if s, isService := l.base.Services[svc]; isService && s.FromSource() && !hasSource(l, s.Repo) {
			repos[s.Repo] = true
		}
	}

	here := append(ownServices(l, slices.Collect(maps.Keys(l.base.Services))), adding...)
	packages := l.base.PackageRepos(here)

	for _, repo := range l.base.PackageRepos(adding) {
		if !hasSource(l, repo) {
			repos[repo] = true
		}
	}

	if len(repos) == 0 {
		return nil, nil
	}

	services := lo.FilterMapToSlice(l.t.Services, func(name string, s template.Service) (string, bool) {
		return name, repos[s.Repo]
	})

	known := l.base.PackageRepos(slices.Collect(maps.Keys(l.base.Services)))
	picked := lo.Filter(known, func(repo string, _ int) bool { return repos[repo] })

	resolved, err := source.Resolve(ctx, subset(l.t, services, nil), picked, picks, "")
	if err != nil {
		return nil, err
	}

	var out []repoSwitch

	for _, next := range resolved {
		idx := slices.IndexFunc(l.sources, func(s db.Source) bool { return s.Repo == next.Repo })
		back := servicesOfRepo(l, adding, next.Repo)

		switch {
		case idx < 0 && len(back) == 0 && !slices.Contains(packages, next.Repo):
			return nil, contract.Errorf(contract.Invalid,
				"no service of repo %s runs here: they are shared or run on a remote; lo new a workspace with %s=<ref>",
				next.Repo, next.Repo)
		case idx < 0:
			next.Services = back
			out = append(out, repoSwitch{next: next, services: back})
		default:
			old := l.sources[idx]
			next.Services = union(sourceOf(old).Services, back)
			out = append(out, repoSwitch{old: old, next: next, services: next.Services})
		}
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
			if _, restarts := restart[svc]; l.away(svc) || (l.units[svc].Status == contract.UnitRunning && !restarts) {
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

// replaceSources stops the services that will restart, once life told the keepers, removes the old owned worktrees,
// and records the new sources and how their services now run, refusing first when an owned worktree that goes holds
// unsaved work. It returns the old worktrees that stay because others use them.
func (c *Core) replaceSources(
	ctx context.Context,
	life lifecycle,
	l *loaded,
	switched []repoSwitch,
	restart map[string]string,
	replans map[string]db.InsertUnitParams,
	force bool,
) ([]contract.KeptWorktree, error) {
	leaving := func(s db.Source) bool {
		return s.Owner == l.row.ID &&
			slices.ContainsFunc(switched, func(sw repoSwitch) bool { return sw.old.Repo == s.Repo })
	}

	if !force {
		if err := c.refuseUnsaved(ctx, switched, leaving); err != nil {
			return nil, err
		}
	}

	if err := c.stopSwitched(ctx, life, l, slices.Sorted(maps.Keys(restart))); err != nil {
		return nil, err
	}

	var kept []contract.KeptWorktree

	for _, sw := range switched {
		if sw.old.Owned != 0 && sw.old.Path != "" {
			users, err := c.leaveWorktree(ctx, sw.old, leaving, force)
			if err != nil {
				return nil, err
			}

			if len(users) > 0 {
				kept = append(kept, keptWorktree(sw.old, users))
			}
		}

		n := sw.next
		if err := c.change(ctx, nil, l.row.ID, contract.EventSourceMaterialized, n.Repo,
			fmt.Sprintf("%s switched to %s", n.Repo, n.Ref), func(q *db.Queries) error {
				if err := recordSwitch(ctx, q, l, sw); err != nil {
					return err
				}

				return setRuns(ctx, q, l.row.ID, sw.services, replans)
			}); err != nil {
			return nil, err
		}
	}

	return kept, nil
}

// stopSwitched stops the services, once life told the keepers.
func (c *Core) stopSwitched(ctx context.Context, life lifecycle, l *loaded, services []string) error {
	units := lo.Map(services, func(name string, _ int) db.Unit { return l.units[name] })
	life.stopping(ctx, units)

	for _, u := range units {
		if err := c.stopUnit(ctx, l.row, u); err != nil {
			return err
		}
	}

	return nil
}

// recordSwitch records the source a switch moves a repository to: in place of its old one, with the services that now
// run from it, or as a new one when the workspace had none.
func recordSwitch(ctx context.Context, q *db.Queries, l *loaded, sw repoSwitch) error {
	n := sw.next

	if sw.old.Repo == "" {
		return insertSources(ctx, q, l.row.ID, creation{t: l.base, mode: l.row.Mode, sources: []contract.Source{n}})
	}

	if err := q.ReplaceSource(ctx, db.ReplaceSourceParams{
		Ref: n.Ref, ChosenBy: string(n.ChosenBy), Location: string(n.Location), Worktree: n.Worktree,
		CommitSha: n.Commit, Owner: l.row.ID, Repo: n.Repo,
	}); err != nil {
		return fmt.Errorf("record source %s: %w", n.Repo, err)
	}

	return q.SetSourceServices(ctx, db.SetSourceServicesParams{
		Services: strings.Join(n.Services, servicesJoinSep), Owner: l.row.ID, Repo: n.Repo,
	})
}

// hasSource reports whether l has a source of repo.
func hasSource(l *loaded, repo string) bool {
	return slices.ContainsFunc(l.sources, func(s db.Source) bool { return s.Repo == repo })
}

// servicesOfRepo are the services among names that run from repo, sorted.
func servicesOfRepo(l *loaded, names []string, repo string) []string {
	return slices.Sorted(slices.Values(lo.Filter(names, func(name string, _ int) bool {
		s, isService := l.base.Services[name]

		return isService && s.FromSource() && s.Repo == repo
	})))
}

// union is a and b with each name once, sorted.
func union(a, b []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(slices.Concat(a, b))))
}

// refuseUnsaved refuses a switch while an owned worktree it would remove holds unsaved work.
func (c *Core) refuseUnsaved(ctx context.Context, switched []repoSwitch, leaving func(db.Source) bool) error {
	for _, sw := range switched {
		unsaved, err := c.unsavedOf(ctx, sw.old, leaving)
		if err != nil {
			return err
		}

		if len(unsaved) > 0 {
			return contract.Forceable(contract.Errorf(contract.Conflict,
				"%s has work that is not saved anywhere else; commit it to a branch; --force deletes it: %v",
				sw.old.Path, unsaved))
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
func (c *Core) restartSwitched(
	ctx context.Context,
	l *loaded,
	restart map[string]string,
	resources []string,
) (contract.Workspace, error) {
	ru := &run{l: l, causes: map[string]error{}, noCache: map[string]bool{}}

	var err error
	if ru.paths, err = c.materialize(ctx, l.row.ID, c.worktreesRoot(l.row.Template, l.row.Slug), ru.emit); err != nil {
		return contract.Workspace{}, err
	}

	if err = c.refresh(ctx, l); err != nil {
		return contract.Workspace{}, err
	}

	if len(restart) > 0 || len(resources) > 0 {
		if err = c.prepareMoved(ctx, l); err != nil {
			return contract.Workspace{}, err
		}
	}

	for _, name := range resources {
		c.startResource(ctx, ru, name)
	}

	for svc, action := range restart {
		ru.noCache[svc] = action == template.SwitchRebuild
	}

	if err = c.upLinks(ctx, l, ru, slices.Collect(maps.Keys(restart)), contract.UpRequest{}); err != nil {
		return contract.Workspace{}, err
	}

	for _, svc := range order(l.t, slices.Collect(maps.Keys(restart))) {
		c.startService(ctx, ru, svc)
	}

	if err = c.applyRoutes(ctx); err != nil {
		return contract.Workspace{}, err
	}

	if len(restart) > 0 || len(resources) > 0 {
		return c.settle(ctx, l)
	}

	return c.Get(ctx, l.row.Name)
}
