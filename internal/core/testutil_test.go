package core_test

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state"
)

// git runs git in dir, isolated from the user's own git configuration.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git",
		append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
	cmd.Env = source.GitEnv("GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// newRepo creates root/name, a clone of the bare remote root/name.git, with one commit on develop pushed to it.
func newRepo(t *testing.T, root, name string) string {
	t.Helper()

	origin := filepath.Join(root, name+".git")
	clone := filepath.Join(root, name)

	git(t, root, "init", "--bare", "--initial-branch=develop", origin)
	git(t, root, "clone", "--quiet", origin, clone)
	git(t, clone, "commit", "--quiet", "--allow-empty", "--message", "init")
	git(t, clone, "push", "--quiet", "origin", "develop")

	return clone
}

// The pre-push hook runs these tests with its GIT_DIR set. The repositories of the tests must stay their own: with
// GIT_DIR inherited, their `git commit` landed on the branch being pushed.
func TestTheRepositoriesOfTheTestsIgnoreTheGitDirOfAHook(t *testing.T) {
	root := t.TempDir()
	hooked := newRepo(t, root, "hooked")
	head := filepath.Join(hooked, ".git", "refs", "heads", "develop")

	before, err := os.ReadFile(head)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("GIT_DIR", filepath.Join(hooked, ".git"))

	repo := newRepo(t, root, "booking-service")

	if after, _ := os.ReadFile(head); string(after) != string(before) {
		t.Errorf("the hook's repository moved from %s to %s", before, after)
	}

	if _, err = os.Stat(filepath.Join(repo, ".git", "refs", "heads", "develop")); err != nil {
		t.Errorf("the test's repository has no commit: %v", err)
	}
}

// newCore returns a core whose home and state live in a temporary directory, with a template called name holding
// yaml in its template directory, and the services i provides.
func newCore(t *testing.T, i do.Injector, name, yaml string) *core.Core {
	t.Helper()

	c, _ := newCoreAt(t, i, name, yaml)

	return c
}

// newCoreAt is [newCore] that also returns the core's home directory.
func newCoreAt(t *testing.T, i do.Injector, name, yaml string) (*core.Core, string) {
	t.Helper()

	return newCoreWith(t, i, config.Settings{}, name, yaml)
}

// newCoreWith is [newCoreAt] with the machine settings settings, whose template directory it sets.
func newCoreWith(t *testing.T, i do.Injector, settings config.Settings, name, yaml string) (*core.Core, string) {
	t.Helper()

	settings.Templates = []string{writeTemplate(t, t.TempDir(), name, yaml)}

	return coreOn(t, i, config.Fixed(settings))
}

// newCoreOnFile is [newCoreAt] for a core that follows a config.yaml, as a lo that runs does; it also returns that
// file. Nothing has written the file yet, so the template is in the directory templates beside it, the default.
func newCoreOnFile(t *testing.T, i do.Injector, name, yaml string) (*core.Core, string, string) {
	t.Helper()

	dir := t.TempDir()
	file := filepath.Join(dir, "config.yaml")
	writeTemplate(t, filepath.Join(dir, "templates"), name, yaml)

	settings, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}

	c, home := coreOn(t, i, settings)

	return c, home, file
}

// writeTemplate writes yaml as the template called name in the template directory dir, which it returns.
func writeTemplate(t *testing.T, dir, name, yaml string) string {
	t.Helper()

	write(t, filepath.Join(dir, name, "localspace.yaml"), yaml)

	return dir
}

// coreOn returns a core with the machine settings settings, and its home, which holds its state.
func coreOn(t *testing.T, i do.Injector, settings *config.Live) (*core.Core, string) {
	t.Helper()

	home := t.TempDir()

	store, err := state.Open(t.Context(), filepath.Join(home, "localspace.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Shutdown(context.WithoutCancel(t.Context())) })

	return core.New(settings, home, store, i), home
}

// processEngine stands in for engine.native where a test starts nothing.
type processEngine struct{}

func (processEngine) Runs() []contract.RunKind                 { return []contract.RunKind{contract.RunProcess} }
func (processEngine) Endpoint(context.Context) (string, error) { return "", nil }
func (processEngine) HostAlias() string                        { return "" }

func (processEngine) Start(context.Context, contract.Unit) (contract.Handle, error) {
	return contract.Handle{}, nil
}

func (processEngine) Status(context.Context, contract.Unit, contract.Handle) (string, error) {
	return contract.UnitExited, nil
}
func (processEngine) Stop(context.Context, contract.Unit, contract.Handle) error   { return nil }
func (processEngine) Remove(context.Context, contract.Unit, contract.Handle) error { return nil }

func (processEngine) Logs(context.Context, contract.Unit, contract.Handle, bool, io.Writer) error {
	return nil
}

func (processEngine) Exec(context.Context, contract.Unit, contract.Handle, []string, contract.Stdio) (int, error) {
	return 0, nil
}

func (processEngine) RunOnce(context.Context, contract.Unit, []string, io.Reader) (string, error) {
	return "", nil
}

func (processEngine) EnsureVolume(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func (processEngine) RemoveOwner(context.Context, string, string) error          { return nil }
func (processEngine) RemoveVolume(context.Context, string, string, string) error { return nil }

// withProcessEngine returns an injector providing [processEngine] as engine.native.
func withProcessEngine() do.Injector {
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", processEngine{})

	return i
}
