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
func (c *Core) Templates(context.Context) ([]contract.TemplateSummary, error) {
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

			t, report, loadErr := template.Load(tdir, file, template.TemplateMode)
			if loadErr != nil {
				return nil, loadErr
			}

			out = append(out, summarize(e.Name(), tdir, t, len(report.Problems)))
		}
	}

	return out, nil
}

func summarize(name, dir string, t template.Template, problems int) contract.TemplateSummary {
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

		s.Services = append(s.Services, contract.TemplateService{
			Name: n, Repo: svc.Repo, Image: svc.Image, Run: run, Framework: found.Framework, Port: svc.Port,
			Expose: svc.Expose,
			Shared: svc.Shared, Shareable: svc.CanShare(),
		})
	}

	for _, n := range slices.Sorted(maps.Keys(t.Resources)) {
		s.Resources = append(s.Resources, contract.TemplateResource{Name: n, Kind: t.Resources[n].Kind})
	}

	return s
}
