package core

import (
	"context"
	"path/filepath"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/desktop"
)

// Editors implements [contract.Core].
func (c *Core) Editors(ctx context.Context, name, svc string) ([]contract.Editor, error) {
	_, framework, err := c.serviceDir(ctx, name, svc)
	if err != nil {
		return nil, err
	}

	return desktop.Installed(framework), nil
}

// OpenIn implements [contract.Core].
func (c *Core) OpenIn(ctx context.Context, name, svc, editor string) (contract.OpenedIn, error) {
	dir, framework, err := c.serviceDir(ctx, name, svc)
	if err != nil {
		return contract.OpenedIn{}, err
	}

	if editor == "" {
		for _, e := range desktop.Installed(framework) {
			if e.Suggested {
				editor = e.ID
			}
		}
	}

	if editor == "" {
		return contract.OpenedIn{}, contract.Errorf(contract.NotFound, "no IDE is installed; name an app with --in")
	}

	if err = desktop.Open(ctx, editor, dir); err != nil {
		return contract.OpenedIn{}, err
	}

	return contract.OpenedIn{Dir: dir, Editor: editor}, nil
}

// serviceDir is the directory a service runs from in its workspace's checkout, and its framework.
func (c *Core) serviceDir(ctx context.Context, name, svc string) (string, string, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return "", "", err
	}

	l, err := c.load(ctx, row)
	if err != nil {
		return "", "", err
	}

	s, ok := l.t.Services[svc]
	if !ok {
		return "", "", contract.Errorf(contract.NotFound, "workspace %s has no service %s", name, svc)
	}

	unit, own := l.units[svc]
	if p, shared := l.shared[svc]; !own && shared {
		return "", "", contract.Errorf(contract.Invalid,
			"%s is the shared instance %s@%s; its code is not in workspace %s", svc, svc, p.instance.Ref, name)
	}

	repo := s.Repo
	if row.Mode == contract.ModeWorktree {
		repo = row.Template
	}

	for _, src := range l.sources {
		if src.Repo != repo {
			continue
		}

		if src.Path == "" {
			return "", "", contract.Errorf(
				contract.Conflict,
				"workspace %s has not been up yet; run lo up %s",
				name,
				name,
			)
		}

		return filepath.Join(src.Path, s.Dir), unit.Framework, nil
	}

	return "", "", contract.Errorf(contract.NotFound, "workspace %s has no source for %s", name, repo)
}
