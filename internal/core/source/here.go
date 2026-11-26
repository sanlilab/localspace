package source

import (
	"context"
	"path/filepath"
)

// Checkout is the git checkout a directory belongs to.
type Checkout struct {
	// Top is the checkout's root.
	Top string
	// Branch is the checked-out branch; "HEAD" when detached.
	Branch string
	// Repo is the repository's name: the directory holding its main .git.
	Repo string
	// Commit is the checked-out commit.
	Commit string
}

// CheckoutOf returns the checkout that dir is in.
func CheckoutOf(ctx context.Context, dir string) (Checkout, error) {
	g := repoGit{dir: dir}

	top, err := g.run(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return Checkout{}, err
	}

	branch, err := g.run(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return Checkout{}, err
	}

	common, err := g.run(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return Checkout{}, err
	}

	commit, err := g.run(ctx, "rev-parse", "HEAD")
	if err != nil {
		return Checkout{}, err
	}

	return Checkout{Top: top, Branch: branch, Repo: filepath.Base(filepath.Dir(common)), Commit: commit}, nil
}
