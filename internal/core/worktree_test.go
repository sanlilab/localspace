package core_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
	"github.com/sanlilab/localspace/internal/core/source"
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

// An agent checks a repository's .localspace.yaml before `lo up` runs it: the file is read in worktree mode, which
// needs no repos, from the file itself, its directory or a directory below the top of its worktree.
func TestValidateRepoFileChecksWorktreeMode(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	repo := newRepo(t, root, "mailer")
	file := filepath.Join(repo, ".localspace.yaml")
	c := newCore(t, withProcessEngine(), "unused", "services: {}\n")

	if err = os.WriteFile(
		file,
		[]byte("services:\n  worker: {run: process, command: \"sleep 1\"}\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	sub := filepath.Join(repo, "sub")
	if err = os.Mkdir(sub, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{file, repo, sub} {
		report, validateErr := c.ValidateRepoFile(t.Context(), path)
		if validateErr != nil || report.File != file || len(report.Problems) != 0 {
			t.Errorf("%s: %+v, %v; want %s without problems", path, report, validateErr, file)
		}
	}

	if err = os.WriteFile(
		file,
		[]byte("services:\n  worker: {run: process}\n  web: {port: 80, bogus: 1}\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	report, err := c.ValidateRepoFile(t.Context(), repo)
	if err != nil || len(report.Problems) == 0 || report.Problems[0].Line == 0 {
		t.Fatalf("got %+v, %v; want problems at lines", report, err)
	}

	empty := t.TempDir()
	if _, err = c.ValidateRepoFile(t.Context(), empty); err == nil {
		t.Fatal("a directory with no file is valid")
	}
}

// twoOnOneBranch returns a core whose workspaces shop-a and shop-b are up on the branch feature/x of one repository,
// and the worktree that localspace made for shop-a, which both run from.
func twoOnOneBranch(t *testing.T) (*core.Core, string) {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	repo := newRepo(t, root, "booking-service")
	git(t, repo, "branch", "feature/x")
	git(t, repo, "branch", "feature/y")

	c := newCore(t, withProcessEngine(), "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true"}
`, repo))

	newOnBranch(t, c, "shop-a", "feature/x")

	worktree := sourceOf(t, c, "shop-a").Path
	if !sourceOf(t, c, "shop-a").Owned {
		t.Fatalf("shop-a does not own %s", worktree)
	}

	newOnBranch(t, c, "shop-b", "feature/x")

	if got := sourceOf(t, c, "shop-b"); got.Path != worktree || got.Owned {
		t.Fatalf("shop-b runs from %s (owned %v), want %s of shop-a", got.Path, got.Owned, worktree)
	}

	return c, worktree
}

// newOnBranch makes a workspace whose booking runs branch, and starts it.
func newOnBranch(t *testing.T, c *core.Core, name, branch string) {
	t.Helper()

	if _, err := c.New(t.Context(), contract.NewRequest{
		Name: name, Template: "shopping", Picks: map[string]string{"booking": branch},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: name}); err != nil {
		t.Fatal(err)
	}
}

// sourceOf is the one source of the workspace, which must not be broken, with the links of its path resolved.
func sourceOf(t *testing.T, c *core.Core, name string) contract.Source {
	t.Helper()

	ws, err := c.Get(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}

	if ws.Status == contract.StatusBroken || len(ws.Sources) != 1 {
		t.Fatalf("%s is %s with sources %+v", name, ws.Status, ws.Sources)
	}

	// Git resolves the links of a path, which the temporary directory of macOS has.
	src := ws.Sources[0]
	if src.Path, err = filepath.EvalSymlinks(src.Path); err != nil {
		t.Fatal(err)
	}

	return src
}

// Two workspaces on one branch run from one worktree, because git checks a branch out once. The removal of the one
// that made it leaves it to the other, with its unsaved work, also with --force.
func TestARemovalLeavesAWorktreeThatAnotherWorkspaceUses(t *testing.T) {
	t.Parallel()

	for _, force := range []bool{false, true} {
		t.Run(fmt.Sprintf("force %v", force), func(t *testing.T) {
			t.Parallel()

			c, worktree := twoOnOneBranch(t)
			writeNotes(t, worktree)

			removal, err := c.Remove(t.Context(), "shop-a", force)
			if err != nil {
				t.Fatal(err)
			}

			if len(removal.RemovedWorktrees) != 0 || len(removal.KeptWorktrees) != 1 ||
				!strings.HasSuffix(removal.KeptWorktrees[0].String(), "/shop-a/booking-service: used by shop-b") {
				t.Fatalf("removal %+v, want it to keep %s for shop-b", removal, worktree)
			}

			if got := sourceOf(t, c, "shop-b"); got.Path != worktree || !got.Owned {
				t.Fatalf("shop-b has %+v, want it to own %s", got, worktree)
			}

			if _, err = os.Stat(filepath.Join(worktree, "notes.txt")); err != nil {
				t.Errorf("the unsaved work is gone: %v", err)
			}
		})
	}
}

// The last workspace on a worktree removes it, also when a start came in between, and refuses while it holds unsaved
// work.
func TestTheLastWorkspaceOnAWorktreeRemovesIt(t *testing.T) {
	t.Parallel()

	c, worktree := twoOnOneBranch(t)
	notes := writeNotes(t, worktree)

	if _, err := c.Remove(t.Context(), "shop-a", false); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-b"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Remove(t.Context(), "shop-b", false); err == nil {
		t.Fatal("the last workspace went with unsaved work in its worktree")
	}

	if err := os.Remove(notes); err != nil {
		t.Fatal(err)
	}

	removal, err := c.Remove(t.Context(), "shop-b", false)
	if err != nil || !slices.Equal(removal.RemovedWorktrees, []string{worktree}) {
		t.Fatalf("removal %+v (%v), want it to remove %s", removal, err, worktree)
	}

	if _, err = os.Stat(filepath.Dir(worktree)); !os.IsNotExist(err) {
		t.Errorf("the directory of shop-a is still there: %v", err)
	}
}

// writeNotes leaves a file that git does not track in the worktree, and returns it.
func writeNotes(t *testing.T, worktree string) string {
	t.Helper()

	notes := filepath.Join(worktree, "notes.txt")
	if err := os.WriteFile(notes, []byte("wip"), 0o600); err != nil {
		t.Fatal(err)
	}

	return notes
}

// A workspace that was made and never started counts too: it runs from the worktree at its first start.
func TestAWorktreeStaysForAWorkspaceThatHasNotStarted(t *testing.T) {
	t.Parallel()

	c, worktree := twoOnOneBranch(t)

	// It says so too when the one that goes is not the one that made the worktree.
	removal, err := c.Remove(t.Context(), "shop-b", false)
	if err != nil || len(removal.KeptWorktrees) != 1 ||
		!slices.Equal(removal.KeptWorktrees[0].UsedBy, []string{"shop-a"}) {
		t.Fatalf("removal %+v (%v), want it to keep the worktree for shop-a", removal, err)
	}

	if _, err = c.New(t.Context(), contract.NewRequest{
		Name: "shop-c", Template: "shopping", Picks: map[string]string{"booking": "feature/x"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err = c.Remove(t.Context(), "shop-a", false); err != nil {
		t.Fatal(err)
	}

	if _, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-c"}); err != nil {
		t.Fatal(err)
	}

	if got := sourceOf(t, c, "shop-c"); got.Path != worktree || !got.Owned {
		t.Errorf("shop-c has %+v, want it to own %s", got, worktree)
	}
}

// lo set moves only its own workspace to the other branch: the worktree stays on the branch for the one that uses
// it, and the workspace gets another directory.
func TestSetLeavesAWorktreeThatAnotherWorkspaceUses(t *testing.T) {
	t.Parallel()

	c, worktree := twoOnOneBranch(t)

	res, err := c.Set(
		t.Context(),
		contract.SetRequest{Name: "shop-a", Picks: map[string]string{"booking": "feature/y"}},
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Warnings) != 1 || !strings.HasSuffix(res.Warnings[0], "/shop-a/booking-service: used by shop-b") {
		t.Errorf("warnings %q, want that %s stays for shop-b", res.Warnings, worktree)
	}

	if _, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	a, b := sourceOf(t, c, "shop-a"), sourceOf(t, c, "shop-b")
	if a.Path != worktree+"-2" || !a.Owned || b.Path != worktree || !b.Owned {
		t.Fatalf("shop-a has %+v and shop-b %+v, want each to own a worktree", a, b)
	}

	for path, branch := range map[string]string{a.Path: "feature/y", b.Path: "feature/x"} {
		cmd := exec.CommandContext(t.Context(), "git", "-C", path, "branch", "--show-current")
		cmd.Env = source.GitEnv() // a git hook that runs the tests sets GIT_DIR

		head, readErr := cmd.Output()
		if readErr != nil || strings.TrimSpace(string(head)) != branch {
			t.Errorf("%s is on %q (%v), want %s", path, head, readErr, branch)
		}
	}
}

// The directory that a removed workspace left to another one does not hold its name back.
func TestTheNameOfAWorkspaceThatLeftAWorktreeIsFree(t *testing.T) {
	t.Parallel()

	c, worktree := twoOnOneBranch(t)

	if _, err := c.Remove(t.Context(), "shop-a", false); err != nil {
		t.Fatal(err)
	}

	newOnBranch(t, c, "shop-a", "feature/y")

	if got := sourceOf(t, c, "shop-a"); got.Path != worktree+"-2" || !got.Owned {
		t.Errorf("the new shop-a has %+v, want a worktree beside %s", got, worktree)
	}

	if got := sourceOf(t, c, "shop-b"); got.Path != worktree || !got.Owned {
		t.Errorf("shop-b has %+v, want it to own %s", got, worktree)
	}
}
