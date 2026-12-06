package source

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	worktreeDirMode = 0o700
	worktreeCmd     = "worktree"
)

// Materialize returns the checkout a source runs from, creating a worktree under root/<repo> when no
// existing one has the ref, and reports whether localspace owns it. Calling it again reuses the worktree it made,
// also one under an earlier root; a default-ref snapshot is moved to origin's current commit only while it holds no
// unsaved work.
func Materialize(ctx context.Context, s contract.Source, repoDir, root string) (string, bool, error) {
	if s.Location == contract.InWorktree && exists(s.Worktree) {
		return s.Worktree, false, nil
	}

	g := repoGit{dir: repoDir}

	target, err := targetOf(ctx, g, s, root)
	if err != nil {
		return "", false, err
	}

	mine, err := isWorktreeOf(ctx, g, target)
	if err != nil {
		return "", false, err
	}

	if mine {
		if s.ChosenBy == contract.ChosenByDefault && s.Location == contract.OnOrigin {
			if err = refresh(ctx, target, s.Ref); err != nil {
				return "", false, err
			}
		}

		return target, true, nil
	}

	if s.ChosenBy != contract.ChosenByDefault {
		elsewhere, wtErr := g.worktreeOf(ctx, s.Ref)
		if wtErr != nil {
			return "", false, fmt.Errorf("repo %s: %w", s.Repo, wtErr)
		}

		if elsewhere != "" {
			return elsewhere, false, nil
		}
	}

	if s.Location == contract.InWorktree {
		return "", false, contract.Errorf(contract.NotFound, "repo %s: worktree %s is gone", s.Repo, s.Worktree)
	}

	if err = os.MkdirAll(root, worktreeDirMode); err != nil {
		return "", false, fmt.Errorf("create %s: %w", root, err)
	}

	args, err := addArgs(ctx, g, s, target)
	if err != nil {
		return "", false, err
	}

	if _, err = g.run(ctx, args...); err != nil {
		return "", false, fmt.Errorf("repo %s: %w", s.Repo, err)
	}

	return target, true, nil
}

// targetOf is where the worktree of s goes: root/<repo>, or the worktree localspace made for s before the worktrees
// directory changed, which stays where it is.
func targetOf(ctx context.Context, g repoGit, s contract.Source, root string) (string, error) {
	target := filepath.Join(root, s.Repo)
	if !s.Owned || s.Path == "" || s.Path == target {
		return target, nil
	}

	earlier, err := isWorktreeOf(ctx, g, s.Path)
	if err != nil || !earlier {
		return target, err
	}

	return s.Path, nil
}

// addArgs are the git worktree add arguments for a source that no worktree has.
func addArgs(ctx context.Context, g repoGit, s contract.Source, target string) ([]string, error) {
	add := []string{worktreeCmd, "add"}

	if s.ChosenBy == contract.ChosenByDefault {
		ref := s.Ref
		if s.Location == contract.OnOrigin {
			ref = origin + "/" + s.Ref
		}

		return append(add, "--detach", target, ref), nil
	}

	local, err := g.hasRef(ctx, "refs/heads/"+s.Ref)
	if err != nil {
		return nil, fmt.Errorf("repo %s: %w", s.Repo, err)
	}

	if local {
		return append(add, target, s.Ref), nil
	}

	return append(add, "--track", "-b", s.Ref, target, origin+"/"+s.Ref), nil
}

// refresh moves a default-ref snapshot to origin's current commit, unless it holds unsaved work.
func refresh(ctx context.Context, path, ref string) error {
	unsaved, err := Unsaved(ctx, path)
	if err != nil || len(unsaved) > 0 {
		return err
	}

	g := repoGit{dir: path}
	if _, err = g.run(ctx, "fetch", "--quiet", origin); err != nil {
		return contract.Errorf(contract.Unavailable, "refresh %s: %w", path, err)
	}

	if _, err = g.run(ctx, "checkout", "--quiet", "--detach", origin+"/"+ref); err != nil {
		return fmt.Errorf("refresh %s: %w", path, err)
	}

	return nil
}

// isWorktreeOf reports whether path is one of the repository's worktrees.
func isWorktreeOf(ctx context.Context, g repoGit, path string) (bool, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}

	lines, err := g.lines(ctx, worktreeCmd, "list", "--porcelain")
	if err != nil {
		return false, err
	}

	for _, line := range lines {
		if line == "worktree "+resolved || line == "worktree "+path {
			return true, nil
		}
	}

	return false, nil
}

// Unsaved lists what removing the worktree at path would lose: uncommitted changes, untracked files included, and
// commits that no branch, tag or remote reaches. A branch of the source repository outlives the worktree, so
// commits on it are saved, also in a repository with no remote.
func Unsaved(ctx context.Context, path string) ([]string, error) {
	g := repoGit{dir: path}

	status, err := g.lines(ctx, "status", "--porcelain")
	if err != nil {
		return nil, err
	}

	out := lo.Map(status, func(line string, _ int) string { return "uncommitted: " + line })

	count, err := g.run(ctx, "rev-list", "--count", "HEAD", "--not", "--remotes", "--branches", "--tags")
	if err != nil {
		return nil, err
	}

	if n, _ := strconv.Atoi(count); n > 0 {
		out = append(out, fmt.Sprintf(
			"%d commits that no branch, tag or remote holds; run git branch <name> there to keep them", n))
	}

	return out, nil
}

// RemoveWorktree removes a worktree localspace created, with git's own command so the repository forgets it too. A
// worktree already deleted from disk is pruned from the repository instead.
func RemoveWorktree(ctx context.Context, repoDir, path string, force bool) error {
	args := []string{worktreeCmd, "remove", path}

	switch {
	case !exists(path):
		args = []string{worktreeCmd, "prune"}
	case force:
		args = []string{worktreeCmd, "remove", "--force", path}
	}

	if _, err := (repoGit{dir: repoDir}).run(ctx, args...); err != nil {
		return fmt.Errorf("remove worktree %s: %w", path, err)
	}

	return nil
}

// exists reports whether path is set and exists.
func exists(path string) bool {
	if path == "" {
		return false
	}

	_, err := os.Stat(path)

	return err == nil
}
