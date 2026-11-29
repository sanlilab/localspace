package core

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
	"github.com/sanlilab/localspace/internal/core/source"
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

// Templates implements [contract.Core].
func (c *Core) Templates(ctx context.Context) ([]contract.TemplateSummary, error) {
	out := []contract.TemplateSummary{}

	for _, dir := range c.settings.Templates {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue // a template directory that does not exist yet holds no templates
		}

		for _, e := range entries {
			tdir := filepath.Join(dir, e.Name())
			file := filepath.Join(tdir, template.FileName)

			if !e.IsDir() || !exists(file) {
				continue
			}

			t, report, loadErr := template.Load(tdir, file, template.TemplateMode, c.kinds())
			if loadErr != nil {
				return nil, loadErr
			}

			out = append(out, c.summarize(ctx, e.Name(), tdir, t, len(report.Problems)))
		}
	}

	if !c.recording.Load() {
		return out, nil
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
	}

	for _, n := range slices.Sorted(maps.Keys(t.Services)) {
		svc := t.Services[n]

		found := discover.Result{Dockerfile: true, Framework: discover.Image(svc.Image)}
		if svc.FromSource() {
			found = discover.Detect(os.DirFS(filepath.Join(source.ExpandHome(t.Repos[svc.Repo]), svc.Dir)))
		}

		run := contract.RunKind(svc.Run)
		if run == "" {
			run = contract.RunProcess
			if found.Dockerfile {
				run = contract.RunContainer
			}
		}

		var remote contract.Remote
		if svc.FromSource() {
			remote = c.remote(ctx, source.ExpandHome(t.Repos[svc.Repo]))
		}

		s.Services = append(s.Services, contract.TemplateService{
			Name: n, Repo: svc.Repo, Remote: remote, Image: svc.Image, Run: run, Framework: found.Framework,
			Port: svc.Port, Expose: svc.Expose, Shared: svc.Shared, Shareable: svc.CanShare(),
		})
	}

	for _, n := range slices.Sorted(maps.Keys(t.Resources)) {
		r := t.Resources[n]
		users := usersOf(t, n)
		s.Resources = append(s.Resources, contract.TemplateResource{
			Name: n, Kind: r.Kind, Version: r.Version, UsedBy: users,
			Seeded: r.Seed.File != "" || r.Seed.Run != "", ReadonlyRole: r.ReadonlyRole,
			Isolation: c.defaultIsolation(r.Kind), Shareable: c.canIsolate(r.Kind, contract.Database),
			Shared: len(users) > 0 && !slices.ContainsFunc(users, func(u string) bool { return !t.Services[u].Shared }),
		})
	}

	return s
}

// usersOf lists, by name, the services of t that refer to resource res in their env or mount it.
func usersOf(t template.Template, res string) []string {
	users := []string{}

	for _, name := range slices.Sorted(maps.Keys(t.Services)) {
		if slices.ContainsFunc(resourceUses(t, name), func(u contract.ResourceUse) bool { return u.Resource == res }) {
			users = append(users, name)
		}
	}

	return users
}

// defaultIsolation is what a resource of kind gets when lo new names none: this machine's default, else instance.
func (c *Core) defaultIsolation(kind string) contract.Isolation {
	if iso := contract.Isolation(c.settings.Resources[kind].Isolation); iso != "" {
		return iso
	}

	return contract.Instance
}

// canIsolate says the provider of kind supports iso; false when no provider is installed for it.
func (c *Core) canIsolate(kind string, iso contract.Isolation) bool {
	provider, err := c.resource(kind)

	return err == nil && slices.Contains(provider.Isolations(), iso)
}
