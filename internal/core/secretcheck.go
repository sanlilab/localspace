package core

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// CheckSecrets implements [contract.Core].
func (c *Core) CheckSecrets(ctx context.Context, r contract.NewRequest) (contract.SecretCheck, error) {
	dir, full, err := c.templateNamed(r.Template)
	if err != nil {
		return contract.SecretCheck{}, err
	}

	d, err := c.decide(ctx, full, r)
	if err != nil {
		return contract.SecretCheck{}, err
	}

	sources, err := source.Chosen(ctx, subset(d.t, d.here, nil), d.t.PackageRepos(d.here), d.placed.refs)
	if err != nil {
		return contract.SecretCheck{}, err
	}

	uses, err := c.usesOfNew(context.WithValue(ctx, noProbeKey{}, true), creation{
		name: r.Name, template: r.Template, dir: dir, t: d.t, sources: sources, remote: d.placed.remote,
		attrs: r.Attrs, context: cmp.Or(r.Context, r.Match),
	})
	if err != nil {
		return contract.SecretCheck{}, err
	}

	return c.checkSecrets(ctx, r.Template, d.t, d.here, uses, r.Env), nil
}

// CheckRepoSecrets implements [contract.Core].
func (c *Core) CheckRepoSecrets(
	ctx context.Context,
	dir string,
	services []string,
	deps contract.Deps,
) (contract.SecretCheck, error) {
	co, file, ok := repoFileAt(ctx, dir)
	if !ok {
		return contract.SecretCheck{}, contract.Errorf(contract.Invalid,
			"name a template with --template, or run lo secret check inside a worktree of a repository with %s",
			template.RepoFileName)
	}

	l, err := c.loadCheckout(context.WithValue(ctx, noProbeKey{}, true), co, file)
	if err != nil {
		return contract.SecretCheck{}, err
	}

	if err = checkServices(l.base, services); err != nil {
		return contract.SecretCheck{}, err
	}

	names := slices.Collect(maps.Keys(l.base.Services))
	if len(services) > 0 {
		if names, err = selected(l.base, nil, services, l.away, deps); err != nil {
			return contract.SecretCheck{}, err
		}
	}

	here := lo.Reject(names, func(name string, _ int) bool { return l.away(name) })
	slices.Sort(here)

	return c.checkSecrets(ctx, co.Repo, l.base, here, l.remotes, l.overrides), nil
}

// loadCheckout is the workspace of checkout co. When it has none, it is as much of the one that lo up would make as
// tells what its services read: its template, and where its units are.
func (c *Core) loadCheckout(ctx context.Context, co source.Checkout, file string) (*loaded, error) {
	row, _, err := c.rowOf(ctx, co)
	if err != nil {
		return nil, err
	}

	if row != nil {
		return c.load(ctx, *row)
	}

	cr, err := c.creationOf(co, file)
	if err != nil {
		return nil, err
	}

	uses, err := c.usesOfNew(ctx, cr)

	return &loaded{base: cr.t, remotes: uses}, err
}

// usesOfNew are the units that run elsewhere and the external parts of the workspace that cr makes, as a load of it
// would find them.
func (c *Core) usesOfNew(ctx context.Context, cr creation) (map[string]remoteUse, error) {
	uses, err := resolveUses(cr.t, cr.remote, cr.attrs)
	if err != nil {
		return nil, err
	}

	row := db.Workspace{
		Name: cmp.Or(cr.name, unnamed), Template: cr.template, TemplateDir: cr.dir, Context: cr.context,
	}
	sources := lo.Map(cr.sources, func(s contract.Source, _ int) db.Source {
		return db.Source{Repo: s.Repo, Ref: s.Ref}
	})
	c.linkParts(ctx, row, sources, cr.t, uses)

	return uses, nil
}

// checkSecrets says which secrets the services here of t read, and whether the secret store has them. uses are the
// units that run elsewhere, and envs the values that replace the template's.
func (c *Core) checkSecrets(
	ctx context.Context,
	name string,
	t template.Template,
	here []string,
	uses map[string]remoteUse,
	envs map[string]map[string]string,
) contract.SecretCheck {
	problems := []string{}

	for _, part := range partsRead(t, here) {
		if u := uses[part]; u.problem != "" && u.create == nil {
			problems = append(problems, u.problem)
		}
	}

	secrets, unknown := c.secretStates(ctx, readsOf(t, here, uses, envs).secrets)

	return contract.SecretCheck{Template: name, Secrets: secrets, Problems: append(problems, unknown...)}
}

// secretStates says whether the secret store has each secret of used, which maps its path to the services that read
// it, and why the state of some is unknown. A store may list its secrets by other names than it finds them by, so one
// that the list lacks is read. Its value goes nowhere.
func (c *Core) secretStates(ctx context.Context, used map[string][]string) ([]contract.PlanSecret, []string) {
	out := lo.Map(slices.Sorted(maps.Keys(used)), func(path string, _ int) contract.PlanSecret {
		return contract.PlanSecret{Path: path, Status: contract.PlanOK, UsedBy: used[path]}
	})
	if len(out) == 0 {
		return out, nil
	}

	var wg sync.WaitGroup

	// A store that cannot list its secrets may still find them.
	listed, _ := c.Secrets(ctx)
	errs := make([]error, len(out))

	for i, s := range out {
		if !slices.Contains(listed, s.Path) {
			wg.Go(func() { _, errs[i] = c.resolveSecret(ctx, s.Path) })
		}
	}

	wg.Wait()

	var problems []string

	for i, err := range errs {
		found, coded := errors.AsType[*contract.Error](err)

		switch {
		case err == nil:
		case coded && found.Code == contract.NotFound:
			out[i].Status = contract.PlanMissing
		default:
			out[i].Status = contract.PlanUnknown
			problems = appendNew(problems, "the secret store fails: "+err.Error())
		}
	}

	return out, problems
}
