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

// checkUnsaved refuses, naming each, while an owned worktree of owner holds work that removing it would lose.
func (c *Core) checkUnsaved(ctx context.Context, owner, what string) error {
	sources, err := c.store.Q().ListSources(ctx, owner)
	if err != nil {
		return fmt.Errorf("read sources: %w", err)
	}

	var problems []string

	for _, s := range sources {
		if s.Owned == 0 || s.Path == "" {
			continue
		}

		if !exists(s.Path) {
			continue
		}

		unsaved, unsavedErr := source.Unsaved(ctx, s.Path)
		if unsavedErr != nil {
			return unsavedErr
		}

		for _, u := range unsaved {
			problems = append(problems, s.Path+": "+u)
		}
	}

	if len(problems) > 0 {
		return contract.Errorf(contract.Conflict,
			"%s has work that is not saved anywhere else; commit and push it, or use --force:\n%s",
			what, strings.Join(problems, "\n"))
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

// change applies fn and records its event in one transaction, then reports the event to emit.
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
