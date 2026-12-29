package core

import (
	"cmp"
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// Profiles implements [contract.Core].
func (c *Core) Profiles(context.Context) ([]contract.Profile, error) {
	templates := map[string][]contract.ProfileTemplate{}

	for name, dir := range templateDirs(c.settings.Get().Templates) {
		profiles, err := template.Profiles(filepath.Join(dir, template.FileName))
		if err != nil {
			return nil, err
		}

		for profile, part := range profiles {
			part.Template = name
			templates[profile] = append(templates[profile], part)
		}
	}

	return lo.Map(slices.Sorted(maps.Keys(templates)), func(name string, _ int) contract.Profile {
		return contract.Profile{
			Name:      name,
			Templates: sortedByName(templates[name], func(t contract.ProfileTemplate) string { return t.Template }),
		}
	}), nil
}

// Profile implements [contract.Core].
func (c *Core) Profile(ctx context.Context, name string) (contract.Profile, error) {
	parts, err := c.profileParts(ctx, name)
	if err != nil {
		return contract.Profile{}, err
	}

	out := contract.Profile{Name: name}

	for _, p := range parts {
		var d decision
		if d, err = c.decide(ctx, p.t, p.request(contract.NewRequest{})); err != nil {
			return contract.Profile{}, err
		}

		p.Needs = needsOf(d, p.Services)
		if p.All {
			p.Remotes = lo.MapValues(lo.PickByKeys(d.placed.remote, p.Services),
				func(r remoteChoice, _ string) string { return r.name })
		}

		out.Templates = append(out.Templates, p.ProfileTemplate)
	}

	return out, nil
}

// needsOf are the services, then the resources, that d brings besides services.
func needsOf(d decision, services []string) []contract.ProfileNeed {
	need := func(name, kind string) contract.ProfileNeed {
		readers := lo.Filter(slices.Sorted(maps.Keys(d.t.Services)), func(by string, _ int) bool {
			s := d.t.Services[by]

			return by != name && (s.Reaches()[name] || slices.Contains(s.DependsOn, name))
		})

		// A service on a remote needs nothing here. A resource that only such services use comes all the same.
		if here := lo.Intersect(readers, d.here); len(here) > 0 {
			readers = here
		}

		return contract.ProfileNeed{Name: name, Kind: kind, Remote: d.placed.remote[name].name, By: readers}
	}

	added := lo.Without(slices.Sorted(maps.Keys(d.t.Services)), services...)

	return append(
		lo.Map(added, func(name string, _ int) contract.ProfileNeed { return need(name, kindService) }),
		lo.Map(slices.Sorted(maps.Keys(d.t.Resources)), func(name string, _ int) contract.ProfileNeed {
			return need(name, d.t.Resources[name].Kind)
		})...)
}

// NewFromProfile implements [contract.Core].
func (c *Core) NewFromProfile(
	ctx context.Context,
	profile string,
	r contract.NewRequest,
) ([]contract.Workspace, error) {
	if r.Template != "" || r.Context != "" || len(r.Services) > 0 {
		return nil, contract.Errorf(contract.Invalid,
			"a profile gives the templates and the services, and the name of the workspace is the context: "+
				"leave out template, service and context, and add a service with <service>=local")
	}

	parts, err := c.profileParts(ctx, profile)
	if err != nil {
		return nil, err
	}

	requests, err := c.profileRequests(ctx, parts, r)
	if err != nil {
		return nil, err
	}

	rows, err := c.inContext(ctx, r.Name)
	if err != nil {
		return nil, err
	}

	rows = lo.Filter(rows, func(row db.Workspace, _ int) bool {
		return slices.ContainsFunc(parts, func(p profilePart) bool { return p.Template == row.Template })
	})

	// An external part could find two workspaces of one template.
	if len(rows) > 0 {
		return nil, contract.Errorf(contract.Conflict,
			"context %s already has %s: start it with lo up --context %s, or choose another name",
			r.Name, strings.Join(workspaceNames(rows), " and "), r.Name)
	}

	return c.newAll(ctx, requests...)
}

// profilePart is what a profile brings of one template, with the template.
type profilePart struct {
	contract.ProfileTemplate

	t template.Template
}

// profileParts reads the templates that have a service in the profile called name.
func (c *Core) profileParts(ctx context.Context, name string) ([]profilePart, error) {
	all, err := c.Profiles(ctx)
	if err != nil {
		return nil, err
	}

	at := slices.IndexFunc(all, func(p contract.Profile) bool { return p.Name == name })

	switch {
	case at >= 0:
	case len(all) == 0:
		return nil, contract.Errorf(contract.NotFound,
			"no profile %q: write profiles: [%s] at each service that is in it, or at the top of a whole template",
			name, name)
	default:
		return nil, contract.Errorf(contract.NotFound, "no profile %q; the profiles are %s", name,
			strings.Join(lo.Map(all, func(p contract.Profile, _ int) string { return p.Name }), ", "))
	}

	parts := make([]profilePart, len(all[at].Templates))

	for i, pt := range all[at].Templates {
		parts[i].ProfileTemplate = pt

		if _, parts[i].t, err = c.templateNamed(pt.Template); err != nil {
			return nil, err
		}
	}

	return parts, nil
}

// usedBy are the names in t of services and of all that they use: what they need, and its repositories.
func usedBy(t template.Template, services []string) []string {
	// With this answer about what they need, there is no question and so no error.
	all, _ := selected(t, nil, services, func(string) bool { return false }, contract.DepsWith)
	only := t.Only(all)

	return slices.Concat(all, slices.Collect(maps.Keys(only.Resources)), partsRead(t, all), t.PackageRepos(all),
		lo.Map(all, func(name string, _ int) string { return t.Services[name].Repo }))
}

// profileRequests are the requests for the workspaces of parts, with each thing that r says in those that take it.
func (c *Core) profileRequests(
	ctx context.Context,
	parts []profilePart,
	r contract.NewRequest,
) ([]contract.NewRequest, error) {
	requests := lo.Map(parts, func(p profilePart, _ int) contract.NewRequest {
		one := p.request(r)
		if len(parts) > 1 {
			one.Name += "-" + p.Template
		}

		return one
	})

	for _, s := range settingsIn(r) {
		takers, err := c.takers(ctx, parts, r, s)
		if err != nil {
			return nil, err
		}

		for _, i := range takers {
			s.add(&requests[i])
		}
	}

	return requests, nil
}

// request is r for the workspace of p without its settings. What the services of the profile need comes with them,
// unless r says to go on without.
func (p profilePart) request(r contract.NewRequest) contract.NewRequest {
	r.Template, r.Context = p.Template, r.Name
	if !p.All {
		r.Services = p.Services
	}

	r.Deps = cmp.Or(r.Deps, contract.DepsWith)
	r.Picks, r.Attrs = map[string]string{}, map[string]map[string]string{}
	r.Env, r.Isolation = map[string]map[string]string{}, map[string]contract.Isolation{}
	r.Share, r.Own = nil, nil

	return r
}

// setting is one thing that a request says about a service, repository, resource or external part: add makes another
// request say it too.
type setting struct {
	name string
	add  func(to *contract.NewRequest)
}

// settingsIn are the settings of r.
func settingsIn(r contract.NewRequest) []setting {
	var out []setting

	each := func(names []string, add func(to *contract.NewRequest, name string)) {
		for _, name := range names {
			out = append(out, setting{name, func(to *contract.NewRequest) { add(to, name) }})
		}
	}

	each(
		slices.Sorted(maps.Keys(r.Picks)),
		func(to *contract.NewRequest, name string) { to.Picks[name] = r.Picks[name] },
	)
	each(
		slices.Sorted(maps.Keys(r.Attrs)),
		func(to *contract.NewRequest, name string) { to.Attrs[name] = r.Attrs[name] },
	)
	each(slices.Sorted(maps.Keys(r.Env)), func(to *contract.NewRequest, name string) { to.Env[name] = r.Env[name] })
	each(slices.Sorted(maps.Keys(r.Isolation)), func(to *contract.NewRequest, name string) {
		to.Isolation[name] = r.Isolation[name]
	})
	each(r.Share, func(to *contract.NewRequest, name string) { to.Share = append(to.Share, name) })
	each(r.Own, func(to *contract.NewRequest, name string) { to.Own = append(to.Own, name) })

	return out
}

// takers are the indexes of those of parts that setting s of r is for. Templates of one system use the same names, so
// a workspace that uses the name takes it before one of a template that only has it.
func (c *Core) takers(ctx context.Context, parts []profilePart, r contract.NewRequest, s setting) ([]int, error) {
	var use, refuse, fit, have []int

	pick, picked := r.Picks[s.name]

	for i, p := range parts {
		if !p.has(s.name, pick) {
			continue
		}

		try := p.request(r)
		if picked {
			try.Picks[s.name] = pick
		}

		s.add(&try)

		_, err := c.decide(ctx, p.t, try)

		switch uses := slices.Contains(p.uses(r), s.name); {
		case uses && err == nil:
			use = append(use, i)
		case uses && p.hasUnit(s.name):
			// The person means this one, so another template that has the name must not take it without a word.
			refuse = append(refuse, i)
		case err == nil:
			fit = append(fit, i)
		default:
			have = append(have, i)
		}
	}

	// A unit that two of them use must not change in one of them only, without a word.
	if picked && slices.ContainsFunc(use, func(i int) bool { return parts[i].hasUnit(s.name) }) {
		use = append(use, refuse...)
	}

	for _, first := range [][]int{use, refuse, fit, have} {
		if len(first) > 0 {
			return first, nil
		}
	}

	return nil, contract.Errorf(contract.NotFound, "no template of the profile has %s: %s", s.name,
		strings.Join(lo.Map(parts, func(p profilePart, _ int) string { return p.Template }), ", "))
}

// uses are the names in the template of p of all that its workspace uses: the services of the profile with what they
// need, and the repositories of those that a pair of r adds.
func (p profilePart) uses(r contract.NewRequest) []string {
	if p.All {
		return slices.Concat(slices.Collect(maps.Keys(p.t.Services)), slices.Collect(maps.Keys(p.t.Resources)),
			slices.Collect(maps.Keys(p.t.External)), slices.Collect(maps.Keys(p.t.Repos)))
	}

	added := lo.Filter(slices.Collect(maps.Keys(r.Picks)), func(name string, _ int) bool {
		return lo.HasKey(p.t.Services, name)
	})

	return append(usedBy(p.t, p.Services), lo.Filter(usedBy(p.t, added), func(name string, _ int) bool {
		return lo.HasKey(p.t.Repos, name)
	})...)
}

// has reports whether the template of p has something called name. A repository would take local as a branch.
func (p profilePart) has(name, pick string) bool {
	return p.hasUnit(name) || lo.HasKey(p.t.External, name) || pick != localPick && lo.HasKey(p.t.Repos, name)
}

// hasUnit reports whether the template of p has a service or a resource called name.
func (p profilePart) hasUnit(name string) bool {
	return lo.HasKey(p.t.Services, name) || lo.HasKey(p.t.Resources, name)
}
