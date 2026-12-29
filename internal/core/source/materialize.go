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
// unsaved work. taken says which directories under root another source has.
func Materialize(
	ctx context.Context,
	s contract.Source,
	repoDir, root string,
	taken func(path string) (bool, error),
) (string, bool, error) {
	// A source can own a worktree that it found: the workspace that made it is gone, and left it to this one.
	if s.Location == contract.InWorktree && exists(s.Worktree) {
		return s.Worktree, s.Owned && SameDir(s.Path, s.Worktree), nil
	}

	g := repoGit{dir: repoDir}

	target, err := targetOf(ctx, g, s, root, taken)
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

	if err = addWorktree(ctx, g, s, target); err != nil {
		return "", false, err
	}

	return target, true, nil
}

// addWorktree creates the worktree of s at target.
func addWorktree(ctx context.Context, g repoGit, s contract.Source, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), worktreeDirMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(target), err)
	}

	args, err := addArgs(ctx, g, s, target)
	if err != nil {
		return err
	}

	if _, err = g.run(ctx, args...); err != nil {
		return fmt.Errorf("repo %s: %w", s.Repo, err)
	}

	return nil
}

// targetOf is where the worktree of s goes: the one localspace made for s before, which stays where it is when the
// worktrees directory changes, or root/<repo>, with a number when another source has that directory.
func targetOf(
	ctx context.Context,
	g repoGit,
	s contract.Source,
	root string,
	taken func(path string) (bool, error),
) (string, error) {
	if s.Owned && s.Path != "" {
		if made, err := isWorktreeOf(ctx, g, s.Path); err != nil || made {
			return s.Path, err
		}
	}

	target := filepath.Join(root, s.Repo)

	for n := 2; ; n++ {
		if used, err := taken(target); err != nil || !used {
			return target, err
		}

		target = filepath.Join(root, fmt.Sprintf("%s-%d", s.Repo, n))
	}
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

// SameDir reports whether a and b are one directory that exists, also when a link leads to it.
func SameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}

	ai, err := os.Stat(a)
	if err != nil {
		return false
	}

	bi, err := os.Stat(b)

	return err == nil && os.SameFile(ai, bi)
}

// exists reports whether path is set and exists.
func exists(path string) bool {
	if path == "" {
		return false
	}

	_, err := os.Stat(path)

	return err == nil
}
