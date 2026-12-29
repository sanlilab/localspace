package core

import (
	"context"
	"fmt"
	"os"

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
		// A worktree under root can be another source's by now: its first owner left it to one that uses it.
		taken := func(path string) (bool, error) {
			users, usersErr := worktreeUsers(ctx, c.store.Q(), path, func(o db.Source) bool {
				return o.Owner == s.Owner && o.Repo == s.Repo
			})

			return len(users) > 0, usersErr
		}

		path, owned, matErr := source.Materialize(ctx, sourceOf(s), s.RepoDir, root, taken)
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
