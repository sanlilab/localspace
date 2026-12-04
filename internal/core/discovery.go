package core

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// filesFn gives the files of a service's directory in the source it runs from, nil when it has none.
type filesFn func(service string) fs.FS

// sourceFiles reads services from sources just resolved, before any worktree exists: a checkout on disk as it is,
// a branch or commit through git.
func sourceFiles(ctx context.Context, t template.Template, sources []contract.Source) filesFn {
	return func(service string) fs.FS {
		dir := t.Services[service].Dir

		for _, s := range sources {
			if !slices.Contains(s.Services, service) {
				continue
			}

			if s.Location == contract.InWorktree {
				return os.DirFS(filepath.Join(s.Worktree, dir))
			}

			return source.Tree(ctx, t.RepoDir(s.Repo), s.Commit, dir)
		}

		return nil
	}
}

// stateFiles reads services from a workspace's recorded sources: the worktree when there is one.
func stateFiles(ctx context.Context, t template.Template, sources []db.Source) filesFn {
	return func(service string) fs.FS {
		dir := t.Services[service].Dir

		for _, s := range sources {
			if !slices.Contains(servicesOf(s), service) {
				continue
			}

			switch {
			case s.Path != "":
				return os.DirFS(filepath.Join(s.Path, dir))
			case s.Worktree != "":
				return os.DirFS(filepath.Join(s.Worktree, dir))
			}

			return source.Tree(ctx, s.RepoDir, s.CommitSha, dir)
		}

		return nil
	}
}

// planService fixes how a service runs, recorded on its unit until its source changes: what the template names,
// and for the rest what discovery finds in its source. Without a run, a source with a Dockerfile
// runs as a container and any other as a process with the command discovery found.
func (c *Core) planService(
	ctx context.Context,
	pins map[contract.RunKind][2]string,
	name string,
	s template.Service,
	files fs.FS,
) (db.InsertUnitParams, error) {
	found := discover.Result{Dockerfile: true} // a service without a source keeps the container default

	switch {
	case !s.FromSource():
		found.Framework = discover.Image(s.Image)
	case files != nil:
		found = discover.Detect(files)
	}

	kind, err := runKind(name, s, found)
	if err != nil {
		return db.InsertUnitParams{}, err
	}

	command, setup := s.Command, s.Setup
	if kind == contract.RunProcess {
		command, setup = processCommands(s, found)
	}

	if kind == contract.RunProcess && command == "" {
		what := "nothing it knows"
		if found.Framework != "" {
			what = found.Framework + " without a script that starts it"
		}

		return db.InsertUnitParams{}, contract.Errorf(contract.Invalid,
			"service %s has no Dockerfile and no command, and discovery found %s; set command in the template",
			name, what)
	}

	engine, endpoint, err := c.pin(ctx, pins, kind)
	if err != nil {
		return db.InsertUnitParams{}, err
	}

	return db.InsertUnitParams{
		Name: name, Kind: kindService, Run: string(kind), Engine: engine, Endpoint: endpoint,
		Status: contract.UnitStopped, Command: command, Setup: setup, Framework: found.Framework,
	}, nil
}

// processCommands is what starts a process service and what runs before it: the template's command, else the one
// discovery found; the install, the template's in place of the one discovery found, then the template's setup, so a
// template adds its migration without repeating an install it may not know how to write.
func processCommands(s template.Service, found discover.Result) (string, string) {
	command := cmp.Or(s.Command, found.Command)
	install := s.Install.Step(found.Setup)

	switch {
	case install == "":
		return command, s.Setup
	case s.Setup == "":
		return command, install
	}

	return command, install + " && " + s.Setup
}

func runKind(name string, s template.Service, found discover.Result) (contract.RunKind, error) {
	switch {
	case s.Run == string(contract.RunProcess):
		return contract.RunProcess, nil
	case s.Run == string(contract.RunContainer) && !found.Dockerfile:
		return "", contract.Errorf(contract.Invalid,
			"service %s: run: container needs a Dockerfile in its source; drop run to run it as a process", name)
	case s.Run == string(contract.RunContainer) || found.Dockerfile:
		return contract.RunContainer, nil
	case len(s.Mounts) > 0:
		return "", contract.Errorf(contract.Invalid,
			"service %s mounts volumes, which needs a container, but its source has no Dockerfile", name)
	}

	return contract.RunProcess, nil
}

// effective is l's template with each service's run, command and setup as its unit records them, so code that
// starts a service reads one place.
func effective(l *loaded) template.Template {
	t := l.base
	t.Services = maps.Clone(l.base.Services)

	for name, s := range t.Services {
		if l.away(name) {
			// Nothing of it runs here: no port, no public address, no route.
			s.Port, s.Expose, s.Host = 0, false, ""
			t.Services[name] = s

			continue
		}

		u, ok := l.serviceUnit(name)
		if !ok || u.Run == "" {
			continue
		}

		s.Run = u.Run

		if u.Command != "" {
			s.Command = u.Command
		}

		if u.Setup != "" {
			s.Setup = u.Setup
		}

		t.Services[name] = s
	}

	return t
}

// backfillFrameworks names again the framework of services whose unit records none, or only Docker: a workspace
// created before discovery saw Dockerfiles, or a source that gained a package.json since. How they run is
// untouched. It runs after materialize, so it reads the sources as they are now.
func (c *Core) backfillFrameworks(ctx context.Context, l *loaded) error {
	if err := c.refresh(ctx, l); err != nil {
		return err
	}

	files := stateFiles(ctx, l.base, l.sources)
	changed := false

	for name, u := range l.units {
		if u.Kind != kindService || (u.Framework != "" && u.Framework != discover.Docker) {
			continue
		}

		fsys := files(name)
		if fsys == nil {
			continue
		}

		found := discover.Detect(fsys)
		if found.Framework == "" || found.Framework == u.Framework {
			continue
		}

		if err := c.store.Q().SetUnitFramework(ctx, db.SetUnitFrameworkParams{
			Framework: found.Framework, Owner: l.row.ID, Name: name,
		}); err != nil {
			return fmt.Errorf("record the framework of %s: %w", name, err)
		}

		changed = true
	}

	if !changed {
		return nil
	}

	return c.refresh(ctx, l)
}
