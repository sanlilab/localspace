package source

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/template"
)

// cloneOf clones repo of t into its directory when the template gives the repo's URL and the clone is not there yet.
func cloneOf(ctx context.Context, t template.Template, repo string) error {
	url := t.Repos[repo].URL
	if url == "" {
		return nil
	}

	if err := cloneInto(ctx, url, t.RepoDir(repo)); err != nil {
		return fmt.Errorf("repo %s: %w", repo, err)
	}

	return nil
}

// cloneInto makes dir a clone of the repository at url, unless it is one already. It refuses a directory that holds
// something else, such as a clone of another repository, rather than use it.
func cloneInto(ctx context.Context, url, dir string) error {
	cloned, err := isClone(ctx, url, dir)
	if cloned || err != nil {
		return err
	}

	parent := filepath.Dir(dir)
	if err = os.MkdirAll(parent, worktreeDirMode); err != nil {
		return fmt.Errorf("create %s: %w", parent, err)
	}

	// -- keeps a URL from becoming an option of git clone.
	if _, err = (repoGit{dir: parent}).run(ctx, "clone", "--quiet", "--", url, dir); err != nil {
		return contract.Errorf(contract.Unavailable, "clone %s: %w", url, err)
	}

	return nil
}

// isClone reports whether dir is a clone of the repository at url; false when nothing is there. It refuses a
// directory that holds something else.
func isClone(ctx context.Context, url, dir string) (bool, error) {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("read %s: %w", dir, err)
	}

	got, err := (repoGit{dir: dir}).run(ctx, "remote", "get-url", origin)
	if !exists(filepath.Join(dir, ".git")) || err != nil || !sameRepository(got, url) {
		return false, contract.Errorf(contract.Conflict,
			"%s is not a clone of %s: move it away, or choose another directory for the clone", dir, url)
	}

	return true, nil
}
