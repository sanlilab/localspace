package source_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
)

// `lo rm` must see work that exists only in a worktree it opened: an untracked file, then a commit that no branch,
// tag or remote reaches. A commit on a branch of the source repository is saved, pushed or not, because the branch
// outlives the worktree.
func TestUnsavedSeesUncommittedAndUnreachableWork(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	payment := newRepo(t, root, "payment-service")
	git(t, payment, "push", "--quiet", "origin", "develop:refs/heads/fix/y")
	git(t, payment, "fetch", "--quiet", "origin")

	s := contract.Source{
		Repo: "payment-service", Ref: "fix/y", ChosenBy: contract.ChosenExplicitly, Location: contract.OnOrigin,
	}

	path, owned, err := source.Materialize(t.Context(), s, payment, filepath.Join(root, "worktrees", "shop-b"),
		func(string) (bool, error) { return false, nil })
	if err != nil || !owned {
		t.Fatalf("materialize: %v (owned %v)", err, owned)
	}

	unsaved := func() []string {
		t.Helper()

		got, unsavedErr := source.Unsaved(t.Context(), path)
		if unsavedErr != nil {
			t.Fatal(unsavedErr)
		}

		return got
	}

	if err = os.WriteFile(filepath.Join(path, "notes.txt"), []byte("wip"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := unsaved(); !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "notes.txt") }) {
		t.Errorf("untracked file: got %v", got)
	}

	git(t, path, "add", "notes.txt")
	git(t, path, "commit", "--quiet", "--message", "notes")

	if got := unsaved(); len(got) != 0 {
		t.Errorf("commit on a local branch: got %v", got)
	}

	git(t, path, "checkout", "--quiet", "--detach")
	git(t, path, "commit", "--quiet", "--allow-empty", "--message", "lost")

	if got := unsaved(); len(got) != 1 || !strings.HasPrefix(got[0], "1 commits that no branch, tag or remote holds") {
		t.Errorf("detached commit: got %v", got)
	}

	git(t, path, "branch", "keep")

	if got := unsaved(); len(got) != 0 {
		t.Errorf("detached commit kept by a branch: got %v", got)
	}
}
