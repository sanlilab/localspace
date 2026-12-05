package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/template"
)

// WorkspaceAt implements [contract.Core]: the worktree-mode workspace of the git worktree dir is in, named after
// its branch, or after its repository and branch when a workspace of another checkout has that name. With create, a
// missing workspace is recorded from the worktree's .localspace.yaml.
func (c *Core) WorkspaceAt(ctx context.Context, dir string, create bool) (string, error) {
	notHere := contract.Errorf(contract.Invalid,
		"name a workspace, or run lo up inside a worktree of a repository with %s", template.RepoFileName)

	co, err := source.CheckoutOf(ctx, dir)
	if err != nil {
		return "", notHere
	}

	file := filepath.Join(co.Top, template.RepoFileName)
	if !exists(file) {
		return "", notHere
	}

	if co.Branch == "HEAD" {
		return "", contract.Errorf(contract.Invalid,
			"%s is on a detached HEAD; check out a branch, whose name becomes the workspace's", co.Top)
	}

	branch := strings.ReplaceAll(co.Branch, "/", "-")
	free := ""

	for _, name := range []string{branch, co.Repo + "--" + branch} {
		row, rowErr := c.store.Q().GetWorkspaceByName(ctx, name)

		switch {
		case rowErr == nil && row.Mode == contract.ModeWorktree && row.TemplateDir == co.Top:
			return name, nil
		case rowErr == nil:
			continue
		case !errors.Is(rowErr, sql.ErrNoRows):
			return "", fmt.Errorf("read workspace %s: %w", name, rowErr)
		case free == "":
			free = name
		}
	}

	switch {
	case free == "":
		return "", contract.Errorf(contract.Conflict,
			"workspaces %s and %s--%s exist for other checkouts; rename the branch or remove one of them", branch,
			co.Repo, branch)
	case !create:
		return "", contract.Errorf(contract.NotFound, "no workspace for %s; run lo up here first", co.Top)
	}

	name := free

	slug, err := checkName(name)
	if err != nil {
		return "", err
	}

	t, err := c.loadTemplate(co.Top, file, template.WorktreeMode)
	if err != nil {
		return "", err
	}

	s := contract.Source{
		Repo: co.Repo, Services: t.SourceServices(), Ref: co.Branch,
		ChosenBy: contract.ChosenExplicitly, Location: contract.InWorktree, Worktree: co.Top, Commit: co.Commit,
	}

	_, err = c.create(ctx, creation{
		name: name, slug: slug, template: co.Repo, dir: co.Top, file: file, mode: contract.ModeWorktree,
		t: t, sources: []contract.Source{s}, context: c.branchContext(co.Branch),
	})

	return name, err
}
