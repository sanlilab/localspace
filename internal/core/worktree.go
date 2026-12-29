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
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// WorkspaceAt implements [contract.Core]: the worktree-mode workspace of the git worktree dir is in, named after
// its branch, or after its repository and branch when a workspace of another checkout has that name. With create, a
// missing workspace is recorded from the worktree's .localspace.yaml.
func (c *Core) WorkspaceAt(ctx context.Context, dir string, create bool) (string, error) {
	co, file, ok := repoFileAt(ctx, dir)
	if !ok {
		return "", contract.Errorf(contract.Invalid,
			"name a workspace, or run lo up inside a worktree of a repository with %s", template.RepoFileName)
	}

	if co.Branch == "HEAD" {
		return "", contract.Errorf(contract.Invalid,
			"%s is on a detached HEAD; check out a branch, whose name becomes the workspace's", co.Top)
	}

	row, free, err := c.rowOf(ctx, co)

	switch {
	case err != nil:
		return "", err
	case row != nil:
		return row.Name, nil
	case free == "":
		branch := branchName(co)

		return "", contract.Errorf(contract.Conflict,
			"workspaces %s and %s--%s exist for other checkouts; rename the branch or remove one of them", branch,
			co.Repo, branch)
	case !create:
		return "", contract.Errorf(contract.NotFound, "no workspace for %s; run lo up here first", co.Top)
	}

	slug, err := checkName(free)
	if err != nil {
		return "", err
	}

	cr, err := c.creationOf(co, file)
	if err != nil {
		return "", err
	}

	cr.name, cr.slug = free, slug
	_, err = c.create(ctx, cr)

	return free, err
}

// repoFileAt is the git checkout that dir is in and its .localspace.yaml, and whether there is one.
func repoFileAt(ctx context.Context, dir string) (source.Checkout, string, bool) {
	co, err := source.CheckoutOf(ctx, dir)
	if err != nil {
		return co, "", false
	}

	file := filepath.Join(co.Top, template.RepoFileName)

	return co, file, exists(file)
}

// branchName is the branch of co as the name of its workspace has it.
func branchName(co source.Checkout) string { return strings.ReplaceAll(co.Branch, "/", "-") }

// rowOf is the workspace of checkout co. When it has none, the row is nil, and the name is the one that a new
// workspace gets, which is empty when workspaces of other checkouts have both names it could get.
func (c *Core) rowOf(ctx context.Context, co source.Checkout) (*db.Workspace, string, error) {
	free := ""

	for _, name := range []string{branchName(co), co.Repo + "--" + branchName(co)} {
		row, err := c.store.Q().GetWorkspaceByName(ctx, name)

		switch {
		case err == nil && row.Mode == contract.ModeWorktree && row.TemplateDir == co.Top:
			return &row, "", nil
		case err == nil:
			continue
		case !errors.Is(err, sql.ErrNoRows):
			return nil, "", fmt.Errorf("read workspace %s: %w", name, err)
		case free == "":
			free = name
		}
	}

	return nil, free, nil
}

// creationOf is the workspace that lo up makes for checkout co from its template file, without a name.
func (c *Core) creationOf(co source.Checkout, file string) (creation, error) {
	t, err := c.loadTemplate(co.Top, file, template.WorktreeMode)
	if err != nil {
		return creation{}, err
	}

	s := contract.Source{
		Repo: co.Repo, Services: t.SourceServices(), Ref: co.Branch,
		ChosenBy: contract.ChosenExplicitly, Location: contract.InWorktree, Worktree: co.Top, Commit: co.Commit,
	}

	return creation{
		template: co.Repo, dir: co.Top, file: file, mode: contract.ModeWorktree,
		t: t, sources: []contract.Source{s}, context: c.branchContext(co.Branch),
	}, nil
}
