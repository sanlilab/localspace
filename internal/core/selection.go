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

// selected are the services a workspace has once names join those in has. A needed service that away says runs on a
// remote joins without a question, as nothing of it is installed; deps decides about the others.
func selected(
	t template.Template,
	has, names []string,
	away func(string) bool,
	deps contract.Deps,
) ([]string, error) {
	in := lo.SliceToMap(slices.Concat(has, names), func(name string) (string, bool) { return name, true })
	added := map[string]bool{}
	refusal := &contract.NeedsError{}

	for queue := slices.Sorted(slices.Values(names)); len(queue) > 0; queue = queue[1:] {
		name := queue[0]
		if away(name) {
			continue
		}

		var missing []string

		for _, need := range t.NeedsOf(name) {
			switch {
			case in[need]:
			case away(need):
				in[need] = true
			default:
				missing = append(missing, need)
			}
		}

		if len(missing) == 0 || deps == contract.DepsWithout {
			continue
		}

		if !added[name] {
			refusal.Services = append(refusal.Services, contract.ServiceNeeds{Service: name, Needs: missing})
		}

		for _, need := range missing {
			if !added[need] {
				added[need] = true
				queue = append(queue, need)
			}
		}
	}

	refusal.Add = slices.Sorted(maps.Keys(added))

	if len(added) > 0 && deps != contract.DepsWith {
		return nil, contract.Errorf(contract.Conflict, "%w", refusal)
	}

	maps.Copy(in, added)

	return slices.Sorted(maps.Keys(in)), nil
}

// checkServices refuses a name that is no service of t.
func checkServices(t template.Template, names []string) error {
	for _, name := range names {
		if _, ok := t.Services[name]; !ok {
			return contract.Errorf(contract.NotFound, "the template has no service %s", name)
		}
	}

	return nil
}

// checkUsed refuses a name of a resource or an external part of full that no service of a workspace uses: used is full
// with only the services of that workspace.
func checkUsed(full, used template.Template, names []string) error {
	for _, name := range names {
		if lo.HasKey(full.Resources, name) && !lo.HasKey(used.Resources, name) ||
			lo.HasKey(full.External, name) && !lo.HasKey(used.External, name) {
			return contract.Errorf(contract.Invalid, "no service of the workspace uses %s", name)
		}
	}

	return nil
}

// newSelection are the services of t that a new workspace has: those r selects and those it says something else
// about, with what they need; nil, which is all of them, when it selects none.
func newSelection(t template.Template, r contract.NewRequest) ([]string, error) {
	if len(r.Services) == 0 {
		return nil, nil
	}

	names := slices.Concat(r.Services, r.Share, r.Own)

	for key := range r.Picks {
		if _, isService := t.Services[key]; isService {
			names = append(names, key)
		}
	}

	if err := checkServices(t, names); err != nil {
		return nil, err
	}

	placed, err := placeRequest(t, r.Picks, r.Own)
	if err != nil {
		return nil, err
	}

	return selected(t, nil, lo.Uniq(names), placed.isAway, r.Deps)
}

// picksHere is picks for a request that selects names by name: such a service runs here, also when t gives it a default
// remote, unless picks says where it runs.
func picksHere(t template.Template, names []string, picks map[string]string) map[string]string {
	out := map[string]string{}

	for _, name := range names {
		if t.Services[name].Default != "" {
			out[name] = localPick
		}
	}

	maps.Copy(out, picks)

	return out
}

func (p placement) isAway(name string) bool {
	_, away := p.remote[name]

	return away
}

// rowTemplate is the template of a workspace as the workspace reads it, with only the services it has, and the
// template as written.
func (c *Core) rowTemplate(ctx context.Context, row db.Workspace) (template.Template, template.Template, error) {
	full, err := c.loadTemplate(row.TemplateDir, row.TemplateFile, modeOf(row))
	if err != nil {
		return full, full, err
	}

	names, err := c.store.Q().ListWorkspaceServices(ctx, row.ID)
	if err != nil {
		return full, full, fmt.Errorf("read the services of %s: %w", row.Name, err)
	}

	if len(names) == 0 {
		return full, full, nil
	}

	return full.Only(names), full, nil
}

// viewTemplate is [Core.rowTemplate] for ws, a view of row, in which it lists the services the workspace leaves out.
func (c *Core) viewTemplate(ctx context.Context, row db.Workspace, ws *contract.Workspace) (template.Template, error) {
	t, full, err := c.rowTemplate(ctx, row)
	ws.Absent = absent(t, full)

	return t, err
}

// loadFor is the workspace of row for a start as r asks, once the services that r names have joined it, with the
// services and resources to start: those that joined because a named one needs them too. A restart adds none.
func (c *Core) loadFor(
	ctx context.Context,
	row db.Workspace,
	r contract.UpRequest,
	restarts bool,
) (*loaded, []string, []string, error) {
	l, err := c.load(ctx, row)
	if err != nil {
		return nil, nil, nil, err
	}

	names := r.Services

	if !restarts {
		var added []string
		if added, err = c.include(ctx, l, names, picksHere(l.full, names, nil), r.Deps); err != nil {
			return nil, nil, nil, err
		}

		names = lo.Union(names, added)

		// A restart did this before it stopped anything.
		if err = c.placeGained(ctx, l, names, picksHere(l.full, r.Services, nil)); err != nil {
			return nil, nil, nil, err
		}
	}

	services, resources, err := selection(l.t, names)

	return l, services, resources, err
}

// absent are the services of full that t, what a workspace reads of it, leaves out, sorted.
func absent(t, full template.Template) []string {
	return lo.Filter(slices.Sorted(maps.Keys(full.Services)), func(name string, _ int) bool {
		_, has := t.Services[name]

		return !has
	})
}

// include gives the workspace of l the services among names that its template has and it does not, with what they
// need as deps says, reads l again, and returns the services it added. picks are the branches and remotes the request gives them.
func (c *Core) include(
	ctx context.Context,
	l *loaded,
	names []string,
	picks map[string]string,
	deps contract.Deps,
) ([]string, error) {
	names = lo.Intersect(absent(l.base, l.full), names)
	if len(names) == 0 {
		return nil, nil
	}

	placed, err := placeRequest(l.full, picks, nil)
	if err != nil {
		return nil, err
	}

	has := slices.Collect(maps.Keys(l.base.Services))

	all, err := selected(l.full, has, names, placed.isAway, deps)
	if err != nil {
		return nil, err
	}

	added := lo.Without(all, has...)

	if err = c.installServices(ctx, l, l.full.Only(all), added, placed); err != nil {
		return nil, err
	}

	fresh, err := c.load(ctx, l.row)
	if err != nil {
		return nil, err
	}

	*l = *fresh

	return added, nil
}

// installServices records that the workspace of l has the services added too: a source for each new repository of
// theirs, their remotes, and the shared instance of each that t shares.
func (c *Core) installServices(
	ctx context.Context,
	l *loaded,
	t template.Template,
	added []string,
	placed placement,
) error {
	here := lo.Reject(added, func(name string, _ int) bool { return placed.isAway(name) })
	shared := lo.Filter(here, func(name string, _ int) bool { return t.Services[name].Shared && !placed.local[name] })

	sources, err := c.sourcesFor(ctx, l, t, here, placed.refs)
	if err != nil {
		return err
	}

	cr := creation{template: l.row.Template, t: t, mode: l.row.Mode, sources: sources}
	_, _, owned := split(t, shared)

	for _, svc := range shared {
		src := sourceFor(sources, t, svc)

		id, sharedErr := c.ensureShared(ctx, cr, svc, owned[svc], src)
		if sharedErr != nil {
			return sharedErr
		}

		cr.sharedIDs = append(cr.sharedIDs, id)
	}

	own := withoutServices(sources, shared, t.PackageRepos(lo.Without(here, shared...)))
	choices := lo.PickBy(placed.remote, func(name string, _ remoteChoice) bool {
		return slices.Contains(added, name) || lo.HasKey(t.Resources, name) && l.lacks(name)
	})
	// A workspace that has all of its template records no services.
	chosen := lo.Intersect(added, absent(l.base, l.full))
	news := lo.Union(added, slices.Sorted(maps.Keys(choices)))

	return c.change(ctx, nil, l.row.ID, contract.EventServicesAdded, "", "added "+strings.Join(news, ", "),
		func(q *db.Queries) error {
			for _, name := range chosen {
				if err = q.AddWorkspaceService(ctx, db.AddWorkspaceServiceParams{
					WorkspaceID: l.row.ID, Service: name,
				}); err != nil {
					return fmt.Errorf("record service %s: %w", name, err)
				}
			}

			for _, id := range cr.sharedIDs {
				if err = q.InsertSharedUser(ctx, db.InsertSharedUserParams{
					SharedID: id, WorkspaceID: l.row.ID,
				}); err != nil {
					return fmt.Errorf("record use of %s: %w", id, err)
				}
			}

			if err = recordRemotes(ctx, q, l.row.ID, choices, nil); err != nil {
				return err
			}

			return recordAddedSources(ctx, q, l, t, own)
		})
}

// sourcesFor are the sources that services of t run from: the ones the workspace of l has, which stay where they
// are, and new ones for the other repositories.
func (c *Core) sourcesFor(
	ctx context.Context,
	l *loaded,
	t template.Template,
	services []string,
	refs map[string]string,
) ([]contract.Source, error) {
	var (
		sources  []contract.Source
		resolved []string
	)

	for _, s := range l.sources {
		if names := servicesFrom(t, services, s.Repo); len(names) > 0 {
			src := sourceOf(s)
			src.Services = names
			sources = append(sources, src)
			resolved = append(resolved, names...)
		}
	}

	rest := subset(t, lo.Without(services, resolved...), nil)
	packages := lo.Reject(t.PackageRepos(services), func(repo string, _ int) bool { return hasSource(l, repo) })
	picks := lo.PickBy(refs, func(name, _ string) bool {
		_, isService := rest.Services[name]

		return isService
	})

	fresh, err := source.Resolve(ctx, rest, packages, picks, "")

	return append(sources, fresh...), err
}

// servicesFrom are the services among names that run from repo, sorted.
func servicesFrom(t template.Template, names []string, repo string) []string {
	return slices.Sorted(slices.Values(lo.Filter(names, func(name string, _ int) bool {
		s, isService := t.Services[name]

		return isService && s.FromSource() && s.Repo == repo
	})))
}

// recordAddedSources records sources: a repository that l has gets the services that now run from it too.
func recordAddedSources(
	ctx context.Context,
	q *db.Queries,
	l *loaded,
	t template.Template,
	sources []contract.Source,
) error {
	for _, s := range sources {
		i := slices.IndexFunc(l.sources, func(had db.Source) bool { return had.Repo == s.Repo })
		if i < 0 {
			added := creation{t: t, mode: l.row.Mode, sources: []contract.Source{s}}
			if err := insertSources(ctx, q, l.row.ID, added); err != nil {
				return err
			}

			continue
		}

		if err := q.SetSourceServices(ctx, db.SetSourceServicesParams{
			Services: strings.Join(union(servicesOf(l.sources[i]), s.Services), servicesJoinSep),
			Owner:    l.row.ID, Repo: s.Repo,
		}); err != nil {
			return fmt.Errorf("record the services of %s: %w", s.Repo, err)
		}
	}

	return nil
}

// warnAbsent tells what starts without a service that the workspace does not have: each service of started that needs
// it, and each resource that it seeds.
func warnAbsent(ru *run, started []string) {
	l := ru.l
	left := absent(l.base, l.full)

	for _, name := range started {
		missing := lo.Intersect(l.full.NeedsOf(name), left)
		if len(missing) == 0 {
			continue
		}

		text := fmt.Sprintf("%s starts without %s", name, strings.Join(missing, " and "))
		unset := lo.Reject(slices.Sorted(maps.Keys(l.full.Services[name].Env)), func(key string, _ int) bool {
			_, kept := l.base.Services[name].Env[key]
			_, overridden := l.overrides[name][key]

			return kept || overridden
		})

		if len(unset) > 0 {
			text += ", so it has no " + strings.Join(unset, ", ")
		}

		ru.warnings = append(ru.warnings, fmt.Sprintf("%s; lo up %s --service %s adds %s", text, l.row.Name,
			strings.Join(missing, ","), strings.Join(missing, " and ")))
	}

	for _, name := range slices.Sorted(maps.Keys(l.resources)) {
		by := l.full.Resources[name].Seed.Service
		if l.resources[name].SeededAt == "" && slices.Contains(left, by) {
			ru.warnings = append(ru.warnings, fmt.Sprintf(
				"%s is not seeded, as %s runs its seed; lo up %s --service %[2]s adds %[2]s", name, by, l.row.Name))
		}
	}
}
