package core_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// `lo up` inside an agent's worktree of a repository with .localspace.yaml must run that worktree as it is, named
// after its branch, and never treat it as localspace's to remove.
func TestUpInsideAWorktreeRunsThatWorktree(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	repo := newRepo(t, root, "mailer")
	worktree := filepath.Join(root, "mailer-feature-x")
	git(t, repo, "worktree", "add", "--quiet", "-b", "feature/x", worktree)

	if err = os.WriteFile(filepath.Join(worktree, ".localspace.yaml"), []byte(
		"services:\n  worker: {run: process, command: \"while :; do sleep 1; done\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	c := newCore(t, withProcessEngine(), "unused", "services: {}\n")

	name, err := c.WorkspaceAt(t.Context(), worktree, true)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = c.Up(t.Context(), contract.UpRequest{Name: name}); err != nil {
		t.Fatal(err)
	}

	ws, err := c.Get(t.Context(), "feature-x")
	if err != nil {
		t.Fatal(err)
	}

	if ws.Mode != contract.ModeWorktree || len(ws.Sources) != 1 || ws.Sources[0].Path != worktree ||
		ws.Sources[0].Owned {
		t.Fatalf("got %+v", ws)
	}
}

// Two repositories with .localspace.yaml on the same branch both get a workspace: the second is named after its
// repository and branch, and finds that workspace again.
func TestWorktreesOfTwoRepositoriesOnOneBranchBothGetAWorkspace(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	c := newCore(t, withProcessEngine(), "unused", "services: {}\n")

	var names []string

	for _, repo := range []string{"web", "api", "api"} {
		worktree := filepath.Join(root, repo+"-feature-x")
		if len(names) < 2 {
			git(t, newRepo(t, root, repo), "worktree", "add", "--quiet", "-b", "feature/x", worktree)

			if err = os.WriteFile(filepath.Join(worktree, ".localspace.yaml"), []byte(
				"services:\n  app: {run: process, command: \"true\"}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		name, atErr := c.WorkspaceAt(t.Context(), worktree, true)
		if atErr != nil {
			t.Fatal(atErr)
		}

		names = append(names, name)
	}

	if want := []string{"feature-x", "api--feature-x", "api--feature-x"}; !slices.Equal(names, want) {
		t.Fatalf("names %v, want %v", names, want)
	}
}
