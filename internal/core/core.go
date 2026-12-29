// Package core is the orchestration module: it plans and applies workspaces from templates and keeps their state.
// It returns contract values only; the kernel's CLI and the ui module's API render them.
package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the core is provided under in the kernel's injector.
const ServiceName = contract.CoreService

// Module plugs the core into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides the state and the core, and adds the core's commands.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamed(r.Injector(), state.ServiceName, func(i do.Injector) (*state.Store, error) {
		home, err := config.EnsureHomeOf(i)
		if err != nil {
			return nil, err
		}

		return state.Open(context.Background(), filepath.Join(home, "localspace.db"))
	})
	do.ProvideNamed(r.Injector(), ServiceName, func(i do.Injector) (contract.Core, error) {
		// The settings come first: a config.yaml that lo refuses stops it before it makes anything.
		settings, err := config.LiveOf(i)
		if err != nil {
			return nil, err
		}

		home, err := config.HomeOf(i)
		if err != nil {
			return nil, err
		}

		store, err := do.InvokeNamed[*state.Store](i, state.ServiceName)
		if err != nil {
			return nil, err
		}

		c := New(settings, home, store, i)
		c.notifier = desktopNotify

		if err = c.followMovedTemplates(context.Background()); err != nil {
			return nil, err
		}

		return c, nil
	})
	do.ProvideNamed(r.Injector(), contract.UsersService, func(i do.Injector) (contract.ProviderUsers, error) {
		return coreOf(i)
	})

	registerChecks(r)

	return nil
}

// Core implements [contract.Core].
type Core struct {
	settings *config.Live
	home     string
	store    *state.Store
	i        do.Injector
	// capacities caches each engine endpoint's capacity ("engine endpoint" → contract.Capacity).
	capacities sync.Map
	// remotes caches each repository's origin remote (repository directory → contract.Remote).
	remotes sync.Map
	// reach caches what the ready checks of remotes said ("<workspace ID>/<unit>" → reachEntry).
	reach sync.Map
	// remoteWait is how long a start waits for a remote that a service depends on.
	remoteWait time.Duration
	// origins asks the origins of repositories for their branches, for the lists that a form shows.
	origins *source.Origins
	// originWait is how long a plan or a list of branches waits for an origin.
	originWait time.Duration
	// notifier shows a desktop notification; nil shows none, as in a core made for a test.
	notifier func(ctx context.Context, text string)
	// free is the memory the machine has available and what the filesystem of a path has free.
	free func(ctx context.Context, path string) (uint64, uint64, error)
}

// New returns a core for the machine settings, keeping its files in home and its state in store, which whoever
// opened it closes; it reaches engines, resources, secret stores, the proxy and the keepers of modules through the
// injector i.
func New(settings *config.Live, home string, store *state.Store, i do.Injector) *Core {
	// The injector that a provider gets remembers that the core is being built. The core looks services up long
	// after that, so through it one that was built with the core would look like a circle. The root does not
	// remember.
	return &Core{
		settings: settings, home: home, store: store, i: i.RootScope(), free: hostFree, remoteWait: remoteWait,
		originWait: originWait, origins: source.NewOrigins(),
	}
}

// ValidateTemplate implements [contract.Core].
func (c *Core) ValidateTemplate(_ context.Context, name string) (contract.TemplateReport, error) {
	dir, err := c.findTemplate(name)
	if err != nil {
		return contract.TemplateReport{}, err
	}

	return template.Validate(dir, c.kinds())
}

// ValidateRepoFile implements [contract.Core].
func (c *Core) ValidateRepoFile(ctx context.Context, path string) (contract.TemplateReport, error) {
	path, err := filepath.Abs(config.ExpandHome(path))
	if err != nil {
		return contract.TemplateReport{}, fmt.Errorf("resolve %s: %w", path, err)
	}

	info, err := os.Stat(path)
	if err != nil {
		return contract.TemplateReport{}, contract.Errorf(contract.NotFound, "no file or directory %s", path)
	}

	file := path

	if info.IsDir() {
		file = filepath.Join(path, template.RepoFileName)

		if !exists(file) {
			var inWorktree bool
			if _, file, inWorktree = repoFileAt(ctx, path); !inWorktree {
				return contract.TemplateReport{}, contract.Errorf(contract.NotFound,
					"no %s in %s or the git worktree it is in", template.RepoFileName, path)
			}
		}
	}

	_, report, err := template.Load(filepath.Dir(file), file, template.WorktreeMode, c.kinds())

	return report, err
}

// TemplateBranches implements [contract.Core].
func (c *Core) TemplateBranches(ctx context.Context, name, match string) ([]contract.RepoBranches, error) {
	dir, err := c.findTemplate(name)
	if err != nil {
		return nil, err
	}

	t, _, err := c.readTemplate(dir, filepath.Join(dir, template.FileName), template.TemplateMode)
	if err != nil {
		return nil, err
	}

	return c.origins.Branches(ctx, t, match, c.originWait)
}

// findTemplate returns the directory of the template called name, refusing a name found in more than one template
// directory rather than picking one.
func (c *Core) findTemplate(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." ||
		strings.HasPrefix(name, template.SharedPrefix) {
		return "", contract.Errorf(contract.Invalid, "%q is not a template name", name)
	}

	var found []string

	dirs := c.settings.Get().Templates

	for _, dir := range dirs {
		candidate := filepath.Join(dir, name)

		_, err := os.Stat(filepath.Join(candidate, template.FileName))

		switch {
		case err == nil:
			found = append(found, candidate)
		case !errors.Is(err, fs.ErrNotExist):
			return "", fmt.Errorf("look for template %s: %w", name, err)
		}
	}

	switch len(found) {
	case 0:
		return "", contract.Errorf(
			contract.NotFound,
			"no template %q in %s",
			name,
			strings.Join(dirs, ", "),
		)
	case 1:
		return found[0], nil
	default:
		return "", contract.Errorf(contract.Conflict, "template %q is in both %s; rename one",
			name, strings.Join(found, " and "))
	}
}

// followMovedTemplates points the workspaces made from a template under ~/.config/localspace/templates at the same
// template under ~/.localspace/templates, once the configuration moved there.
func (c *Core) followMovedTemplates(ctx context.Context) error {
	from, to, moved := config.MovedTemplates()
	if !moved {
		return nil
	}

	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return fmt.Errorf("read workspaces: %w", err)
	}

	for _, row := range rows {
		rest, under := strings.CutPrefix(row.TemplateDir, from+string(filepath.Separator))
		if !under {
			continue
		}

		dir := filepath.Join(to, rest)
		file := filepath.Join(dir, strings.TrimPrefix(row.TemplateFile, row.TemplateDir+string(filepath.Separator)))

		if err = c.store.Q().SetWorkspaceTemplatePath(ctx, db.SetWorkspaceTemplatePathParams{
			TemplateDir: dir, TemplateFile: file, ID: row.ID,
		}); err != nil {
			return fmt.Errorf("point %s at %s: %w", row.Name, dir, err)
		}
	}

	return nil
}
