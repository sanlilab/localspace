package core_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// An agent deletes its worktree while a workspace runs from it: lo ls must say the workspace is broken rather than
// up, and lo rm must still clean it up.
func TestAWorkspaceWhoseWorktreeIsGoneIsBrokenAndRemovable(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	booking := newRepo(t, root, "booking-service")
	agent := filepath.Join(root, "agent")
	git(t, booking, "worktree", "add", "--quiet", "-b", "feature/x", agent)

	c := newCore(t, withProcessEngine(), "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true"}
`, booking))

	if _, err = c.New(t.Context(), contract.NewRequest{
		Name: "shop-a", Template: "shopping", Picks: map[string]string{"booking": "feature/x"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	if err = os.RemoveAll(agent); err != nil {
		t.Fatal(err)
	}

	list, err := c.List(t.Context())
	if err != nil || len(list) != 1 || list[0].Status != contract.StatusBroken {
		t.Fatalf("got %+v, %v", list, err)
	}

	if _, err = c.Remove(t.Context(), "shop-a", false); err != nil {
		t.Fatal(err)
	}
}
