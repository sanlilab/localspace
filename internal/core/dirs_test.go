package core_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
)

// A template can give a repo by its URL alone: lo new clones it into the clone directory of the template, and lo up
// makes the worktrees of the workspace in the worktree directory of the machine, not in the localspace home.
func TestARepoGivenByURLIsClonedAndWorktreesGoWhereTheSettingsSay(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	app := newRepo(t, root, "app")
	git(t, app, "push", "--quiet", "origin", "develop:refs/heads/feature")

	clones, worktrees := t.TempDir(), t.TempDir()
	settings := config.Settings{Dirs: config.DirSettings{
		Repos:     filepath.Join(root, "not-for-shopping"),
		Worktrees: worktrees,
		Templates: map[string]config.TemplateDirs{"shopping": {Repos: clones}},
	}}

	c, _ := newCoreWith(t, withProcessEngine(), settings, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: file://%s}
services:
  web: {repo: app, run: process, command: "true"}
`, filepath.Join(root, "app.git")))

	req := contract.NewRequest{Name: "shop-a", Template: "shopping", Picks: map[string]string{"app": "feature"}}
	if _, err := c.New(t.Context(), req); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{filepath.Join(clones, "app"), filepath.Join(worktrees, "shop-a", "app")} {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			t.Errorf("no checkout at %s: %v", dir, err)
		}
	}
}
