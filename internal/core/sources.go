package core

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// checkOut makes every source that the services of ru use a checkout, with the worktrees localspace makes under root.
func (c *Core) checkOut(ctx context.Context, ru *run, root string) error {
	if err := c.addPackageSources(ctx, ru); err != nil {
		return err
	}

	// A workspace that was made again since the check has no checkouts yet.
	if paths, all := ru.l.checkouts(); all && ru.checked {
		ru.paths = paths

		return nil
	}

	paths, err := c.materialize(ctx, ru.l.row.ID, root, ru.emit)
	ru.paths = paths

	return err
}

// materialize makes every source of owner a checkout, with the worktrees localspace makes under root, and records
// where it is, returning repo → path.
func (c *Core) materialize(
	ctx context.Context,
	owner, root string,
	emit func(contract.Event),
) (map[string]string, error) {
	sources, err := c.store.Q().ListSources(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("read sources: %w", err)
	}

	paths := make(map[string]string, len(sources))

	for _, s := range sources {
		path, owned, matErr := source.Materialize(ctx, sourceOf(s), s.RepoDir, root)
		if matErr != nil {
			return nil, matErr
		}

		paths[s.Repo] = path

		if path == s.Path && owned == (s.Owned != 0) {
			continue
		}

		err = c.change(ctx, emit, owner, contract.EventSourceMaterialized, s.Repo,
			fmt.Sprintf("%s at %s from %s", s.Repo, s.Ref, path),
			func(q *db.Queries) error {
				return q.SetSourcePath(ctx, db.SetSourcePathParams{
					Path: path, Owned: boolInt(owned), Owner: owner, Repo: s.Repo,
				})
			})
		if err != nil {
			return nil, err
		}
	}

	return paths, nil
}

// unsavedOf lists the work that removing the worktree of s would lose; none when s is not an owned worktree or the
// worktree is gone.
func unsavedOf(ctx context.Context, s db.Source) ([]string, error) {
	if s.Owned == 0 || s.Path == "" || !exists(s.Path) {
		return nil, nil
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
		unsaved, unsavedErr := unsavedOf(ctx, s)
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

// removeWorktrees removes owner's owned worktrees, never the ones localspace did not create.
func (c *Core) removeWorktrees(ctx context.Context, owner string, force bool) ([]string, error) {
	sources, err := c.store.Q().ListSources(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("read sources: %w", err)
	}

	removed := []string{}

	for _, s := range sources {
		if s.Owned == 0 || s.Path == "" {
			continue
		}

		if err = source.RemoveWorktree(ctx, s.RepoDir, s.Path, force); err != nil {
			return removed, err
		}

		removed = append(removed, s.Path)

		err = c.change(ctx, nil, owner, contract.EventWorktreeRemoved, s.Repo, "removed worktree "+s.Path,
			func(q *db.Queries) error {
				return q.SetSourcePath(ctx, db.SetSourcePathParams{Owner: owner, Repo: s.Repo})
			})
		if err != nil {
			return removed, err
		}
	}

	return removed, nil
}

// change applies fn and records its event in one transaction, then reports the event to emit, which may be nil.
func (c *Core) change(
	ctx context.Context,
	emit func(contract.Event),
	owner, typ, unit, msg string,
	fn func(q *db.Queries) error,
) error {
	var ev contract.Event

	err := c.store.Tx(ctx, func(q *db.Queries) error {
		if err := fn(q); err != nil {
			return err
		}

		var evErr error
		ev, evErr = insertEvent(ctx, q, owner, typ, unit, msg)
		return evErr
	})
	if err == nil && emit != nil {
		emit(ev)
	}

	return err
}

func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}

	return 0
}
