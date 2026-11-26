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

// `lo rm` must see work that exists only in a worktree it opened: an untracked file, then a commit never pushed;
// once pushed, nothing is at risk.
func TestUnsavedSeesUncommittedAndUnpushedWork(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	payment := newRepo(t, root, "payment-service")
	git(t, payment, "push", "--quiet", "origin", "develop:refs/heads/fix/y")
	git(t, payment, "fetch", "--quiet", "origin")

	s := contract.Source{
		Repo: "payment-service", Ref: "fix/y", ChosenBy: contract.ChosenExplicitly, Location: contract.OnOrigin,
	}

	path, owned, err := source.Materialize(t.Context(), s, payment, filepath.Join(root, "worktrees", "shop-b"))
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

	if got := unsaved(); !slices.Equal(got, []string{"1 commits not on any remote"}) {
		t.Errorf("unpushed commit: got %v", got)
	}

	git(t, path, "push", "--quiet", "origin", "fix/y")

	if got := unsaved(); len(got) != 0 {
		t.Errorf("pushed: got %v", got)
	}
}
