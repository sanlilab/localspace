package core_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

const packageTemplate = `
defaults: {ref: develop}
repos: {api: %s, libs: %s}
services:
  api:
    repo: api
    run: process
    command: "true"
    shareable: true
    remotes: {staging: {url: "https://api.example.com"}}
  web: {repo: api, run: process, command: "true"}
`

const packagePart = `packages:
  shared-lib: {repo: libs, path: ., consumers: [api]}
`

// packageCore is a core whose template has api, which uses a package of the repository libs, which no service runs
// from; it also returns the file of the template, the repository libs and the home of the core.
func packageCore(t *testing.T, parts string) (*core.Core, *crashEngine, string, string, string) {
	t.Helper()

	engine := &crashEngine{up: map[string]bool{}, starts: map[string]int{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	root := t.TempDir()
	libs := newRepo(t, root, "libs")
	yaml := fmt.Sprintf(packageTemplate, newRepo(t, root, "api"), libs) + parts
	c, home, file := newCoreOnFile(t, i, "shopping", yaml)

	return c, engine, filepath.Join(filepath.Dir(file), "templates", "shopping", "localspace.yaml"), libs, home
}

// pushBranch makes branch in repo, with one file more than develop.
func pushBranch(t *testing.T, repo, branch string) {
	t.Helper()

	git(t, repo, "checkout", "--quiet", "-b", branch)
	write(t, filepath.Join(repo, branch+".py"), "a")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "--quiet", "--message", branch)
	git(t, repo, "checkout", "--quiet", "develop")
}

func newAndUp(t *testing.T, c *core.Core, r contract.NewRequest) contract.UpResult {
	t.Helper()

	r.Name, r.Template = "shop-a", "shopping"
	if _, err := c.New(t.Context(), r); err != nil {
		t.Fatal(err)
	}

	return up(t, c)
}

func up(t *testing.T, c *core.Core) contract.UpResult {
	t.Helper()

	res, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"})
	if err != nil {
		t.Fatal(err)
	}

	return res
}

func packageSource(ws contract.Workspace) (contract.Source, bool) {
	i := slices.IndexFunc(ws.Sources, func(s contract.Source) bool { return s.Repo == "libs" })
	if i < 0 {
		return contract.Source{}, false
	}

	return ws.Sources[i], true
}

func clock(c *core.Core) func(context.Context, time.Duration) {
	at := time.Now()
	tick := c.NewSupervisorClock(func() time.Time { return at })

	return func(ctx context.Context, d time.Duration) {
		at = at.Add(d)

		tick(ctx)
	}
}

func TestARepositoryOnlyAPackageUsesGetsACheckoutThatRestartsItsConsumers(t *testing.T) {
	t.Parallel()

	c, engine, _, libs, _ := packageCore(t, packagePart)
	pushBranch(t, libs, "feature")

	src, ok := packageSource(newAndUp(t, c, contract.NewRequest{Picks: map[string]string{"libs": "feature"}}).Workspace)
	if !ok || src.Ref != "feature" || !src.Owned || src.Services == nil || len(src.Services) != 0 {
		t.Fatalf("source of the package %+v, want an owned worktree at feature that no service runs from", src)
	}

	look := clock(c)
	look(t.Context(), 0)
	write(t, filepath.Join(src.Path, "mod.py"), "a")
	look(t.Context(), time.Second)
	look(t.Context(), 3*time.Second)

	if api, web := engine.startsOf("api"), engine.startsOf("web"); api != 2 || web != 1 {
		t.Errorf("api started %d times and web %d, want 2 and 1", api, web)
	}
}

func TestSetSwitchesAPackageRepositoryAndRestartsItsConsumers(t *testing.T) {
	t.Parallel()

	c, engine, _, libs, _ := packageCore(t, packagePart)
	pushBranch(t, libs, "feature")
	newAndUp(t, c, contract.NewRequest{})

	res, err := c.Set(t.Context(), contract.SetRequest{Name: "shop-a", Picks: map[string]string{"libs": "feature"}})
	if err != nil {
		t.Fatal(err)
	}

	src, _ := packageSource(res.Workspace)
	if _, err = os.Stat(filepath.Join(src.Path, "feature.py")); err != nil || src.Ref != "feature" {
		t.Errorf("source %+v after the switch: %v", src, err)
	}

	if api, web := engine.startsOf("api"), engine.startsOf("web"); api != 2 || web != 1 {
		t.Errorf("api started %d times and web %d, want 2 and 1", api, web)
	}
}

func TestAPackageRepositoryIsLeftAloneWhileItsConsumersRunElsewhere(t *testing.T) {
	t.Parallel()

	c, _, _, _, _ := packageCore(t, packagePart)

	if src, ok := packageSource(
		newAndUp(t, c, contract.NewRequest{Picks: map[string]string{"api": "remote:staging"}}).Workspace,
	); ok {
		t.Fatalf("source %+v for a package that nothing here uses", src)
	}

	if _, err := c.Set(t.Context(), contract.SetRequest{
		Name: "shop-a", Picks: map[string]string{"libs": "develop"},
	}); err == nil {
		t.Error("lo set took a branch for a repository that nothing here uses")
	}

	res, err := c.Set(t.Context(), contract.SetRequest{Name: "shop-a", Picks: map[string]string{"api": "local"}})
	if err != nil {
		t.Fatal(err)
	}

	if src, ok := packageSource(res.Workspace); !ok || src.Path == "" {
		t.Errorf("source %+v once the consumer runs here, want a checkout", src)
	}
}

func TestASharedConsumerGetsThePackageInItsInstance(t *testing.T) {
	t.Parallel()

	c, _, _, _, home := packageCore(t, packagePart)
	if src, ok := packageSource(newAndUp(t, c, contract.NewRequest{Share: []string{"api"}}).Workspace); ok {
		t.Errorf("the workspace has the source %+v, which only its shared instance uses", src)
	}

	dirs, err := filepath.Glob(filepath.Join(home, "worktrees", "shared", "*", "libs"))
	if err != nil || len(dirs) != 1 {
		t.Fatalf("checkouts of the package for the shared instance: %v, %v", dirs, err)
	}
}

func TestUpAddsThePackageRepositoryThatAnOlderWorkspaceLacks(t *testing.T) {
	t.Parallel()

	c, _, file, libs, _ := packageCore(t, "")
	newAndUp(t, c, contract.NewRequest{})

	old, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	write(t, file, string(old)+packagePart)

	if err = os.Rename(libs, libs+".away"); err != nil {
		t.Fatal(err)
	}

	if res := up(t, c); len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "repo libs") {
		t.Errorf("warnings %q, want one for the repository that is not there", res.Warnings)
	}

	if err = os.Rename(libs+".away", libs); err != nil {
		t.Fatal(err)
	}

	res := up(t, c)
	if src, ok := packageSource(res.Workspace); !ok || src.Path == "" || len(res.Warnings) != 0 {
		t.Errorf("source %+v, warnings %q; want a checkout and none", src, res.Warnings)
	}
}
