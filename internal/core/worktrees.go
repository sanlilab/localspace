package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// Git checks a branch out in one worktree at a time, so workspaces on one branch run from the worktree of the first.
// The one that made it owns it. When the owner leaves while others use it, one of those becomes the owner, and the
// last to leave removes it.

// worktreeUsers are the sources that run from the worktree at path, or that will at their next start, by owner. The
// ones that leaving picks do not count.
func worktreeUsers(
	ctx context.Context,
	q *db.Queries,
	path string,
	leaving func(db.Source) bool,
) ([]db.Source, error) {
	all, err := q.ListAllSources(ctx)
	if err != nil {
		return nil, fmt.Errorf("read sources: %w", err)
	}

	return lo.Filter(all, func(s db.Source, _ int) bool {
		return !leaving(s) && source.SameDir(cmp.Or(s.Path, s.Worktree), path)
	}), nil
}

// leaveWorktree lets the owned worktree of s go: to a source that still uses it, or off the disk when none does. It
// returns who uses it still, none when it is removed. leaving picks the sources that leave with s.
func (c *Core) leaveWorktree(
	ctx context.Context,
	s db.Source,
	leaving func(db.Source) bool,
	force bool,
) ([]string, error) {
	var users []db.Source

	leave := func(q *db.Queries) error {
		return q.SetSourcePath(ctx, db.SetSourcePathParams{Owner: s.Owner, Repo: s.Repo})
	}

	// The next owner is found and recorded in one transaction, so it cannot leave in between.
	err := c.store.Tx(ctx, func(q *db.Queries) error {
		var err error
		if users, err = worktreeUsers(ctx, q, s.Path, leaving); err != nil || len(users) == 0 {
			return err
		}

		next := users[0]
		if err = q.SetSourcePath(ctx, db.SetSourcePathParams{
			Path: cmp.Or(next.Path, s.Path), Owned: 1, Owner: next.Owner, Repo: next.Repo,
		}); err != nil {
			return fmt.Errorf("give the worktree %s to its next owner: %w", s.Path, err)
		}

		return leave(q)
	})
	if err != nil {
		return nil, err
	}

	if len(users) > 0 {
		return c.ownerNames(ctx, users)
	}

	if err = source.RemoveWorktree(ctx, s.RepoDir, s.Path, force); err != nil {
		return nil, err
	}

	return nil, c.change(ctx, nil, s.Owner, contract.EventWorktreeRemoved, s.Repo, "removed worktree "+s.Path, leave)
}

// ownerNames are the names of the workspaces and shared instances that the sources belong to, each once, sorted.
func (c *Core) ownerNames(ctx context.Context, sources []db.Source) ([]string, error) {
	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("read workspaces: %w", err)
	}

	instances, err := c.store.Q().ListSharedInstances(ctx)
	if err != nil {
		return nil, fmt.Errorf("read shared instances: %w", err)
	}

	for _, inst := range instances {
		rows = append(rows, sharedRow(inst, db.Workspace{}))
	}

	names := lo.FilterMap(rows, func(row db.Workspace, _ int) (string, bool) {
		return row.Name, slices.ContainsFunc(sources, func(s db.Source) bool { return s.Owner == row.ID })
	})
	slices.Sort(names)

	return names, nil
}

// unsavedOf lists the work that removing the worktree of s would lose; none when s is not an owned worktree, the
// worktree is gone, or a source that leaving does not pick keeps it.
func (c *Core) unsavedOf(ctx context.Context, s db.Source, leaving func(db.Source) bool) ([]string, error) {
	if s.Owned == 0 || s.Path == "" || !exists(s.Path) {
		return nil, nil
	}

	users, err := worktreeUsers(ctx, c.store.Q(), s.Path, leaving)
	if err != nil || len(users) > 0 {
		return nil, err
	}

	return source.Unsaved(ctx, s.Path)
}

// checkUnsaved refuses, naming each, while an owned worktree of owner holds work that removing it would lose.
func (c *Core) checkUnsaved(ctx context.Context, owner, what string) error {
	sources, err := c.store.Q().ListSources(ctx, owner)
	if err != nil {
		return fmt.Errorf("read sources: %w", err)
	}

	var problems []string

	for _, s := range sources {
		unsaved, unsavedErr := c.unsavedOf(ctx, s, ownedBy(owner))
		if unsavedErr != nil {
			return unsavedErr
		}

		for _, u := range unsaved {
			problems = append(problems, s.Path+": "+u)
		}
	}

	if len(problems) > 0 {
		return contract.Forceable(contract.Errorf(contract.Conflict,
			"%s has work that is not saved anywhere else; commit it to a branch; --force deletes it:\n%s",
			what, strings.Join(problems, "\n")))
	}

	return nil
}

// keptWorktree is the worktree of s, which stays for users.
func keptWorktree(s db.Source, users []string) contract.KeptWorktree {
	return contract.KeptWorktree{Path: s.Path, Repo: s.Repo, Ref: s.Ref, UsedBy: users}
}

// ownedBy picks the sources of owner.
func ownedBy(owner string) func(db.Source) bool {
	return func(s db.Source) bool { return s.Owner == owner }
}

// removeWorktrees removes owner's owned worktrees, never the ones localspace did not create, and records in removal
// which went and which stay because others use them, no matter who of them owns it.
func (c *Core) removeWorktrees(ctx context.Context, owner string, force bool, removal *contract.Removal) error {
	sources, err := c.store.Q().ListSources(ctx, owner)
	if err != nil {
		return fmt.Errorf("read sources: %w", err)
	}

	for _, s := range sources {
		if s.Path == "" {
			continue
		}

		var users []string
		if s.Owned != 0 {
			users, err = c.leaveWorktree(ctx, s, ownedBy(owner), force)
		} else {
			users, err = c.othersOnOwned(ctx, s)
		}

		switch {
		case err != nil:
			return err
		case len(users) > 0:
			removal.KeptWorktrees = append(removal.KeptWorktrees, keptWorktree(s, users))
		case s.Owned != 0:
			removal.RemovedWorktrees = append(removal.RemovedWorktrees, s.Path)
		}
	}

	return nil
}

// othersOnOwned are the names of the others that use the worktree of s, which s does not own; none when localspace
// did not create it.
func (c *Core) othersOnOwned(ctx context.Context, s db.Source) ([]string, error) {
	users, err := worktreeUsers(ctx, c.store.Q(), s.Path, ownedBy(s.Owner))
	if err != nil || !slices.ContainsFunc(users, func(u db.Source) bool { return u.Owned != 0 }) {
		return nil, err
	}

	return c.ownerNames(ctx, users)
}

// onlyKeptWorktrees reports whether all that dir holds are worktrees of sources: the ones that an earlier workspace
// left to those that use them.
func onlyKeptWorktrees(ctx context.Context, q *db.Queries, dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}

	if err != nil {
		return false, fmt.Errorf("read %s: %w", dir, err)
	}

	for _, e := range entries {
		users, usersErr := worktreeUsers(ctx, q, filepath.Join(dir, e.Name()), func(db.Source) bool { return false })
		if usersErr != nil || len(users) == 0 {
			return false, usersErr
		}
	}

	return len(entries) > 0, nil
}
