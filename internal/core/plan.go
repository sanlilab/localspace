package core

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/remote"
	"github.com/sanlilab/localspace/internal/core/require"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

const (
	// unnamed is what a message calls a workspace that is only planned and has no name yet.
	unnamed = "the new workspace"
	// originWait is how long a plan waits for the origins of the repositories to tell their branches.
	originWait = 10 * time.Second
)

// Plan implements [contract.Core].
func (c *Core) Plan(ctx context.Context, r contract.NewRequest) (contract.Plan, error) {
	devContext := cmp.Or(r.Context, r.Match)
	if err := checkContext(devContext); err != nil {
		return contract.Plan{}, err
	}

	dir, full, err := c.templateNamed(r.Template)
	if err != nil {
		return contract.Plan{}, err
	}

	p := &planner{c: c, r: r, out: newPlan(r.Template)}

	if err = p.name(ctx); err != nil {
		return contract.Plan{}, err
	}

	if err = p.decide(ctx, full); err != nil {
		return contract.Plan{}, err
	}

	p.domains(full)

	p.row = db.Workspace{
		Name: cmp.Or(r.Name, unnamed), Template: r.Template, TemplateDir: dir, Context: devContext,
	}

	if err = p.repos(ctx); err != nil {
		return contract.Plan{}, err
	}

	if err = p.remotes(ctx); err != nil {
		return contract.Plan{}, err
	}

	p.services(ctx)
	p.resources(ctx)
	p.engines(ctx)
	p.reads(ctx)

	p.out.Ready = len(p.out.Problems) == 0

	return p.out, nil
}

// newPlan is an empty plan, whose lists are written as [] and not null.
func newPlan(name string) contract.Plan {
	return contract.Plan{
		Template: name, Problems: []string{}, Repos: []contract.PlanRepo{}, Services: []contract.PlanService{},
		Resources: []contract.PlanResource{}, External: []contract.RemoteUnit{}, Engines: []contract.PlanEngine{},
		Requires: []contract.PlanRequirement{}, Secrets: []contract.PlanSecret{}, Variables: []contract.PlanVariable{},
	}
}

// planner fills a plan step by step.
type planner struct {
	c   *Core
	r   contract.NewRequest
	d   decision
	row db.Workspace
	// sources are those of the repositories that are on this machine.
	sources []contract.Source
	uses    map[string]remoteUse
	pins    map[contract.RunKind][2]string
	out     contract.Plan
}

// problem adds what is wrong to the plan, once.
func (p *planner) problem(message string) {
	if !slices.Contains(p.out.Problems, message) {
		p.out.Problems = append(p.out.Problems, message)
	}
}

// name checks the name of the workspace, when the request has one. A name that is taken is a problem of the plan.
func (p *planner) name(ctx context.Context) error {
	if p.r.Name == "" {
		return nil
	}

	slug, err := checkName(p.r.Name)
	if err != nil {
		return err
	}

	err = p.c.checkFree(ctx, p.c.store.Q(), p.r.Name, slug, p.r.Template)
	if taken, ok := errors.AsType[*contract.Error](err); ok && taken.Code == contract.Conflict {
		p.problem(taken.Error())

		return nil
	}

	return err
}

// decide takes the request as lo new does. Services that the selected ones need are a problem of the plan, which goes
// on without them.
func (p *planner) decide(ctx context.Context, full template.Template) error {
	d, err := p.c.decide(ctx, full, p.r)

	if needs, ok := errors.AsType[*contract.NeedsError](err); ok {
		p.problem(needs.Error())
		p.out.Needs = needs.Services

		p.r.Deps = contract.DepsWithout
		d, err = p.c.decide(ctx, full, p.r)
	}

	if err != nil {
		return err
	}

	p.d, p.out.Absent = d, absent(d.t, full)

	return nil
}

func (p *planner) domains(t template.Template) {
	p.out.Domains = p.c.missingDomains(t)
	if len(p.out.Domains) > 0 && !p.r.AllowDomains {
		p.problem("this machine does not answer " + strings.Join(p.out.Domains, " and ") +
			", which the template wants: lo new --yes adds them")
	}
}

func (p *planner) repos(ctx context.Context) error {
	t := p.d.t

	asking, cancel := context.WithTimeout(ctx, p.c.originWait)
	defer cancel()

	planned, err := source.Plan(asking, subset(t, p.d.here, nil), t.PackageRepos(p.d.here), p.d.placed.refs, p.r.Match)
	if err != nil {
		return err
	}

	for _, pl := range planned {
		s := pl.Source
		repo := contract.PlanRepo{
			Repo: s.Repo, Services: s.Services, URL: remote.Hide(t.Repos[s.Repo].URL),
			Dir: cmp.Or(s.Worktree, t.RepoDir(s.Repo)), Clone: pl.Clone, Ref: s.Ref, ChosenBy: s.ChosenBy,
			Location: s.Location,
		}

		if pl.Err != nil {
			repo.Problem = pl.Err.Error()
			p.problem(repo.Problem)
		} else if s.Commit != "" {
			p.sources = append(p.sources, s)
		}

		p.out.Repos = append(p.out.Repos, repo)
	}

	return nil
}

// remotes finds where the units that run elsewhere and the external parts are.
func (p *planner) remotes(ctx context.Context) error {
	uses, err := resolveUses(p.d.t, p.d.placed.remote, p.r.Attrs)
	if err != nil {
		return err
	}

	refs := lo.Map(p.out.Repos, func(r contract.PlanRepo, _ int) db.Source {
		return db.Source{Repo: r.Repo, Ref: r.Ref}
	})
	p.c.linkParts(ctx, p.row, refs, p.d.t, uses)
	p.uses = uses

	read := partsRead(p.d.t, p.d.here)
	states := p.c.remoteStates(ctx, p.row, lo.PickBy(uses, func(name string, u remoteUse) bool {
		return !u.own || slices.Contains(read, name)
	}), true)

	for _, name := range slices.Sorted(maps.Keys(states)) {
		state := states[name]

		switch _, isService := p.d.t.Services[name]; {
		case uses[name].own:
			state.Name = name
			p.out.External = append(p.out.External, state)
		case isService:
			p.out.Services = append(p.out.Services, contract.PlanService{
				Name: name, Repo: p.d.t.Services[name].Repo, Remote: &state,
			})
		default:
			r := p.d.t.Resources[name]
			p.out.Resources = append(p.out.Resources, contract.PlanResource{
				Name: name, Kind: r.Kind, Version: r.Version, Remote: &state,
			})
		}

		p.checkRemote(name, state)
	}

	return nil
}

// checkRemote adds the problem of remote name that stops a start: an external part without a source, which gives no
// value to read, or a remote that a service waits for and that does not answer.
func (p *planner) checkRemote(name string, state contract.RemoteUnit) {
	waited := slices.ContainsFunc(p.d.here, func(s string) bool {
		return slices.Contains(p.d.t.Services[s].DependsOn, name)
	})

	switch {
	case state.Problem == "" || p.uses[name].create != nil:
	case state.Status == contract.UnitUnresolved:
		p.problem(state.Problem)
	case waited:
		p.problem(name + " does not answer: " + state.Problem)
	}
}

func (p *planner) services(ctx context.Context) {
	p.pins = make(map[contract.RunKind][2]string)
	files := sourceFiles(ctx, p.d.t, p.sources)

	for _, name := range p.d.here {
		fsys := files(name)

		out, err := p.service(ctx, name, fsys)
		if err != nil {
			p.problem(err.Error())
		}

		if out.Run == contract.RunProcess {
			p.requires(ctx, name, requirements(p.d.t.Services[name], fsys))
		}

		p.out.Services = append(p.out.Services, out)
	}

	p.out.Services = sortedByName(p.out.Services, func(s contract.PlanService) string { return s.Name })
}

// service is how service name would run here, as far as the template and its files, when they are on this machine,
// tell.
func (p *planner) service(ctx context.Context, name string, files fs.FS) (contract.PlanService, error) {
	s := p.d.t.Services[name]
	out := contract.PlanService{
		Name: name, Repo: s.Repo, Run: contract.RunKind(s.Run), Command: s.Command,
		Shared: slices.Contains(p.d.shared, name),
	}

	if files == nil && s.FromSource() {
		if out.Run == "" {
			return out, nil
		}

		var err error

		out.Engine, _, err = p.c.pin(ctx, p.pins, out.Run)

		return out, err
	}

	u, err := p.c.planService(ctx, p.pins, name, s, files)
	if err != nil {
		return out, err
	}

	out.Run, out.Command = contract.RunKind(u.Run), u.Command
	out.Framework, out.Engine = u.Framework, u.Engine

	return out, nil
}

// requires checks what service name needs of this machine. A check command of the template needs the files of its
// repository, so without them only a clone can tell.
func (p *planner) requires(ctx context.Context, name string, specs []require.Spec) {
	dir := p.dirOf(name)
	ask := lo.Filter(specs, func(s require.Spec, _ int) bool { return s.Check == "" || dir != "" })
	found := map[require.Spec]string{}

	for i, problem := range require.Each(ctx, dir, ask) {
		found[ask[i]] = problem
	}

	for _, s := range specs {
		problem, asked := found[s]
		out := contract.PlanRequirement{
			Service: name, Status: contract.PlanOK, Problem: problem,
			TemplateRequirement: requirementView(s),
		}

		switch {
		case !asked:
			out.Status = contract.PlanUnknown
		case problem != "":
			out.Status = contract.PlanMissing
			p.problem(name + ": " + problem)
		}

		p.out.Requires = append(p.out.Requires, out)
	}
}

// dirOf is the directory of service name in the checkout on this machine, or "" when it has none.
func (p *planner) dirOf(name string) string {
	s := p.d.t.Services[name]

	i := slices.IndexFunc(p.sources, func(src contract.Source) bool { return slices.Contains(src.Services, name) })
	if i < 0 {
		return ""
	}

	dir := filepath.Join(cmp.Or(p.sources[i].Worktree, p.d.t.RepoDir(s.Repo)), s.Dir)
	if !exists(dir) {
		return ""
	}

	return dir
}

func (p *planner) resources(ctx context.Context) {
	for _, name := range slices.Sorted(maps.Keys(p.d.t.Resources)) {
		if isAway(p.uses, name) {
			continue
		}

		r := p.d.t.Resources[name]
		plan := unitPlan{pins: p.pins}

		if err := p.c.planResource(ctx, &plan, name, r, p.r.Isolation[name]); err != nil {
			p.problem(err.Error())
		}

		out := contract.PlanResource{Name: name, Kind: r.Kind, Version: cmp.Or(r.Version, p.c.defaultVersion(r.Kind))}
		if len(plan.resources) > 0 {
			out.Isolation = contract.Isolation(plan.resources[0].Isolation)
		}

		p.out.Resources = append(p.out.Resources, out)
	}

	p.out.Resources = sortedByName(p.out.Resources, func(r contract.PlanResource) string { return r.Name })
}

// engines asks each engine that a unit would run on whether it answers.
func (p *planner) engines(ctx context.Context) {
	seen := map[string]bool{}

	for _, kind := range slices.Sorted(maps.Keys(p.pins)) {
		name, endpoint := p.pins[kind][0], p.pins[kind][1]
		if seen[name] {
			continue
		}

		seen[name] = true
		out := contract.PlanEngine{Name: name}

		engine, err := p.c.engine(name)
		if pinger, ok := engine.(contract.Pinger); err == nil && ok {
			err = pinger.Ping(ctx, endpoint)
		}

		if err != nil {
			out.Problem = err.Error()
			p.problem("engine " + name + ": " + out.Problem)
		}

		p.out.Engines = append(p.out.Engines, out)
	}
}
