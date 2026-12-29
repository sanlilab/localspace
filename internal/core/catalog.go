package core

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
	"github.com/sanlilab/localspace/internal/core/require"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// Events implements [contract.Core].
func (c *Core) Events(ctx context.Context, after int64, limit int) ([]contract.Event, error) {
	var (
		rows []db.Event
		err  error
	)

	if after < 0 {
		rows, err = c.store.Q().ListRecentEvents(ctx, int64(limit))
		slices.Reverse(rows)
	} else {
		rows, err = c.store.Q().ListEventsAfter(ctx, db.ListEventsAfterParams{Seq: after, Limit: int64(limit)})
	}

	if err != nil {
		return nil, fmt.Errorf("read events: %w", err)
	}

	out := make([]contract.Event, 0, len(rows))

	for _, r := range rows {
		at, _ := time.Parse(time.RFC3339Nano, r.At)
		out = append(out, contract.Event{
			Seq: r.Seq, At: at, Owner: r.Owner, Type: r.Type, Unit: r.Unit, Message: r.Message,
		})
	}

	return out, nil
}

// templateDirs lists the templates in the template directories dirs, as name and directory. A directory that does
// not exist yet holds no templates.
func templateDirs(dirs []string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, dir := range dirs {
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}

			for _, e := range entries {
				tdir := filepath.Join(dir, e.Name())
				if !e.IsDir() || strings.HasPrefix(e.Name(), template.SharedPrefix) ||
					!exists(filepath.Join(tdir, template.FileName)) {
					continue
				}

				if !yield(e.Name(), tdir) {
					return
				}
			}
		}
	}
}

// Templates implements [contract.Core].
func (c *Core) Templates(ctx context.Context) ([]contract.TemplateSummary, error) {
	out := []contract.TemplateSummary{}

	for name, tdir := range templateDirs(c.settings.Get().Templates) {
		t, report, loadErr := c.readTemplate(tdir, filepath.Join(tdir, template.FileName), template.TemplateMode)
		if loadErr != nil {
			return nil, loadErr
		}

		out = append(out, c.summarize(ctx, name, tdir, t, len(report.Problems)))
	}

	avg, err := c.averages(ctx)
	if err != nil {
		return nil, err
	}

	for i := range out {
		out[i].Usage = templateUsage(out[i], avg[out[i].Name])
	}

	return out, nil
}

func (c *Core) summarize(
	ctx context.Context,
	name, dir string,
	t template.Template,
	problems int,
) contract.TemplateSummary {
	s := contract.TemplateSummary{
		Name: name, Dir: dir, DefaultRef: t.Defaults.Ref, Repos: slices.Sorted(maps.Keys(t.Repos)),
		Services: []contract.TemplateService{}, Resources: []contract.TemplateResource{}, Problems: problems,
		External: templateExternal(t), Packages: templatePackages(t.Packages),
	}

	for _, n := range slices.Sorted(maps.Keys(t.Services)) {
		svc := t.Services[n]

		found := discover.Result{Dockerfile: true, Framework: discover.Image(svc.Image)}
		if svc.FromSource() {
			found = discover.Detect(os.DirFS(filepath.Join(t.RepoDir(svc.Repo), svc.Dir)))
		}

		run := contract.RunKind(svc.Run)
		if run == "" {
			run = contract.RunProcess
			if found.Dockerfile {
				run = contract.RunContainer
			}
		}

		var remote contract.Remote

		var watch []string

		if svc.FromSource() {
			remote = c.remote(ctx, t.RepoDir(svc.Repo))
			watch = watchGlobs(svc, filepath.Join(t.RepoDir(svc.Repo), svc.Dir))
		}

		setup := svc.Setup
		if run == contract.RunProcess {
			_, setup = processCommands(svc, found)
		}

		s.Services = append(s.Services, contract.TemplateService{
			Name: n, Repo: svc.Repo, Remote: remote, Image: svc.Image, Run: run, Framework: found.Framework,
			Setup: setup, Port: svc.Port, Expose: svc.Expose, Shared: svc.Shared, Shareable: svc.CanShare(),
			Remotes: templateRemotes(svc.Remotes), DefaultRemote: svc.Default,
			Needs: t.NeedsOf(n), Profiles: lo.Union(svc.Profiles, t.Profiles),
			Attrs: slices.Sorted(maps.Keys(svc.Attrs)), Restart: templateRestart(svc), Health: templateHealth(svc),
			Requires: templateRequires(svc), Limits: limitsOf(svc), Watch: watch,
		})
	}

	uses := usesOf(t)

	for _, n := range slices.Sorted(maps.Keys(t.Resources)) {
		r := t.Resources[n]
		users := append([]string{}, uses[n]...)
		s.Resources = append(s.Resources, contract.TemplateResource{
			Name:           n,
			Kind:           r.Kind,
			Version:        cmp.Or(r.Version, c.defaultVersion(r.Kind)),
			DefaultVersion: r.Version == 0 && c.defaultVersion(r.Kind) > 0,
			UsedBy:         users,
			Seeded:         r.Seed.File != "" || r.Seed.Run != "",
			ReadonlyRole:   r.ReadonlyRole,
			Isolation:      isolationOf(r, defaultIsolation(c.settings.Get().Resources[r.Kind])),
			Shareable:      r.Image == "" && c.canIsolate(r.Kind, contract.Database),
			Image:          r.Image,
			Shared: len(users) > 0 &&
				!slices.ContainsFunc(users, func(u string) bool { return !t.Services[u].Shared }),
			Remotes:       templateRemotes(r.Remotes),
			DefaultRemote: r.Default,
		})
	}

	return s
}

// defaultIsolation is what a resource gets when lo new names none: the default that the machine's settings for its
// kind give, else instance.
func defaultIsolation(machine config.ResourceDefaults) contract.Isolation {
	return cmp.Or(contract.Isolation(machine.Isolation), contract.Instance)
}

// canIsolate says the provider of kind supports iso; false when no provider is installed for it.
func (c *Core) canIsolate(kind string, iso contract.Isolation) bool {
	provider, err := c.resource(kind)

	return err == nil && slices.Contains(provider.Isolations(), iso)
}

// templateRemotes are remotes as a template summary shows them: their URLs and attributes with secrets masked, sorted
// by name.
func templateRemotes(remotes map[string]template.Remote) []contract.TemplateRemote {
	var out []contract.TemplateRemote

	for _, name := range slices.Sorted(maps.Keys(remotes)) {
		rm := remotes[name]
		out = append(out, contract.TemplateRemote{Name: name, URL: shownURL(rm.URL), Attrs: hideAttrs(rm.Attrs)})
	}

	return out
}

func templateExternal(t template.Template) []contract.TemplateExternal {
	var out []contract.TemplateExternal

	for _, name := range slices.Sorted(maps.Keys(t.External)) {
		e := t.External[name]
		te := contract.TemplateExternal{
			Name: name, Service: e.Service, Start: e.Start, Create: e.Create,
			UsedBy: lo.Filter(slices.Sorted(maps.Keys(t.Services)), func(by string, _ int) bool {
				return t.Services[by].Reaches()[name]
			}),
		}

		if len(e.From) == 0 {
			te.URL = shownURL(e.URL)
		}

		for _, s := range e.From {
			if s.Workspace != nil {
				te.Sources = append(
					te.Sources,
					contract.TemplateSource{
						Template: s.Workspace.Template, Ref: s.Workspace.Ref, Context: s.Workspace.Context,
					},
				)

				continue
			}

			te.Sources = append(te.Sources, contract.TemplateSource{Name: s.Name, URL: shownURL(s.URL)})
		}

		out = append(out, te)
	}

	return out
}

// isolationOf is the isolation resource r gets when lo new names none: instance when it runs its own image, else def.
func isolationOf(r template.Resource, def contract.Isolation) contract.Isolation {
	if r.Image != "" {
		return contract.Instance
	}

	return def
}

// templateRestart is the restart rules of svc as a view shows them; nil when the template sets none.
func templateRestart(svc template.Service) *contract.TemplateRestart {
	if svc.Restart == nil {
		return nil
	}

	r := svc.RestartRules()
	policy := template.PolicyNo

	if r.OnFailure {
		policy = template.PolicyOnFailure
	}

	return &contract.TemplateRestart{
		Policy: policy, Delay: r.Delay.String(), Max: r.Max, Window: r.Window.String(),
	}
}

// templateHealth is the health rules of svc as a view shows them; nil when the template sets none.
func templateHealth(svc template.Service) *contract.TemplateHealth {
	h, ok := svc.HealthRules()
	if !ok {
		return nil
	}

	return &contract.TemplateHealth{
		Check: svc.Health.Check, Every: h.Every.String(), Timeout: h.Timeout.String(), Retries: h.Retries,
		Restart: h.Restart,
	}
}

// templatePackages are the packages of a template as a view shows them, sorted by name.
func templatePackages(packages map[string]template.Package) []contract.TemplatePackage {
	var out []contract.TemplatePackage

	for _, name := range slices.Sorted(maps.Keys(packages)) {
		p := packages[name]
		out = append(out, contract.TemplatePackage{Name: name, Repo: p.Repo, Path: p.Path, Consumers: p.Consumers})
	}

	return out
}

// templateRequires are the requirements of svc as a view shows them.
func templateRequires(svc template.Service) []contract.TemplateRequirement {
	return lo.Map(svc.Requires, func(r require.Spec, _ int) contract.TemplateRequirement { return requirementView(r) })
}

func requirementView(r require.Spec) contract.TemplateRequirement {
	return contract.TemplateRequirement{Bin: r.Bin, Lib: r.Lib, Check: r.Check, Version: r.Version, Hint: r.Hint}
}

// limitsOf is the limits of svc as a view shows them; nil when the template sets none.
func limitsOf(svc template.Service) *contract.Limits {
	memory, cpus := svc.LimitValues()
	if memory == 0 && cpus == 0 {
		return nil
	}

	return &contract.Limits{Memory: memory, CPUs: cpus}
}

// defaultVersion is the major version a resource of kind runs when its template names none; 0 for a kind without
// versions, or one no provider serves.
func (c *Core) defaultVersion(kind string) int {
	p, err := c.resource(kind)
	if err != nil {
		return 0
	}

	if v, ok := p.(contract.Versioned); ok {
		return v.DefaultVersion()
	}

	return 0
}
