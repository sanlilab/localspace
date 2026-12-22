package source_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/template"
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

func shopping(repos map[string]template.Repo) template.Template {
	return template.Template{
		Defaults: template.Defaults{Ref: "develop"},
		Repos:    repos,
		Services: map[string]template.Service{
			"booking":        {Repo: "booking-service"},
			"booking-worker": {Repo: "booking-service"},
			"payment":        {Repo: "payment-service"},
			"customer":       {Repo: "customer-service"},
		},
	}
}

// The three ways a source is chosen, and where each one is found: an agent's unpushed
// branch found by --match in its worktree, an explicit branch that exists only on origin, and the default ref, the
// repo's own before defaults.ref. The ticket MELIH-001 must not match MELIH-0010; a match and an explicit pick win
// over the repo's own ref.
func TestResolveChoosesEverySourceAndFindsWhereItIs(t *testing.T) {
	t.Parallel()

	// git reports worktree paths with symlinks resolved (macOS's /var is /private/var).
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	booking := newRepo(t, root, "booking-service")
	payment := newRepo(t, root, "payment-service")
	customer := newRepo(t, root, "customer-service")

	agentWorktree := filepath.Join(root, "agent-wt")
	git(t, booking, "worktree", "add", "--quiet", "-b", "feature/MELIH-001", agentWorktree)
	git(t, booking, "branch", "feature/MELIH-0010")
	git(t, payment, "push", "--quiet", "origin", "develop:refs/heads/fix/y")
	git(t, customer, "push", "--quiet", "origin", "develop:refs/heads/release/next")

	own := func(path string) template.Repo { return template.Repo{Path: path, Ref: "release/next"} }
	tmpl := shopping(map[string]template.Repo{
		"booking-service": own(booking), "payment-service": own(payment), "customer-service": own(customer),
	})

	got, err := source.Resolve(t.Context(), tmpl, nil, map[string]string{"payment": "fix/y"}, "melih-001")
	if err != nil {
		t.Fatal(err)
	}

	want := []contract.Source{
		{
			Repo: "booking-service", Services: []string{"booking", "booking-worker"}, Ref: "feature/MELIH-001",
			ChosenBy: contract.ChosenByMatch, Location: contract.InWorktree, Worktree: agentWorktree,
		},
		{
			Repo: "customer-service", Services: []string{"customer"}, Ref: "release/next",
			ChosenBy: contract.ChosenByDefault, Location: contract.OnOrigin,
		},
		{
			Repo: "payment-service", Services: []string{"payment"}, Ref: "fix/y",
			ChosenBy: contract.ChosenExplicitly, Location: contract.OnOrigin,
		},
	}

	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}

	for i := range want {
		if got[i].Commit == "" {
			t.Errorf("%s: no commit", got[i].Repo)
		}

		got[i].Commit = ""
		if !equal(got[i], want[i]) {
			t.Errorf("got  %+v\nwant %+v", got[i], want[i])
		}
	}
}

func equal(a, b contract.Source) bool {
	return a.Repo == b.Repo && slices.Equal(a.Services, b.Services) && a.Ref == b.Ref && a.ChosenBy == b.ChosenBy &&
		a.Location == b.Location && a.Worktree == b.Worktree
}

// Two branches matching a ticket must stop `lo new` and name both, never pick one.
func TestAmbiguousMatchIsRefused(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	booking := newRepo(t, root, "booking-service")
	git(t, booking, "branch", "feature/ABC-1-cart")
	git(t, booking, "branch", "fix/ABC-1")

	tmpl := template.Template{
		Defaults: template.Defaults{Ref: "develop"},
		Repos:    map[string]template.Repo{"booking-service": {Path: booking}},
		Services: map[string]template.Service{"booking": {Repo: "booking-service"}},
	}

	_, err := source.Resolve(t.Context(), tmpl, nil, nil, "ABC-1")

	var e *contract.Error
	if !errors.As(err, &e) || e.Code != contract.Conflict ||
		!strings.Contains(e.Message, "feature/ABC-1-cart") || !strings.Contains(e.Message, "fix/ABC-1") {
		t.Fatalf("got %v", err)
	}
}

// An unreachable remote must stop resolution, never fall back to the default ref.
func TestFailedFetchIsNeverAFallback(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	payment := newRepo(t, root, "payment-service")
	git(t, payment, "remote", "set-url", "origin", filepath.Join(root, "gone.git"))

	tmpl := template.Template{
		Defaults: template.Defaults{Ref: "develop"},
		Repos:    map[string]template.Repo{"payment-service": {Path: payment}},
		Services: map[string]template.Service{"payment": {Repo: "payment-service"}},
	}

	_, err := source.Resolve(t.Context(), tmpl, nil, nil, "")

	var e *contract.Error
	if !errors.As(err, &e) || e.Code != contract.Unavailable || !strings.Contains(e.Message, "payment-service") {
		t.Fatalf("got %v", err)
	}
}

// A repo given by URL is cloned on its first use. A directory that holds a clone of another repository is never used
// in its place: the workspace would run code from the wrong repository.
func TestResolveClonesARepoGivenByURLAndRefusesAnotherClone(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	newRepo(t, root, "payment-service")
	other := newRepo(t, root, "other")

	url := "file://" + filepath.Join(root, "payment-service.git")
	clone := filepath.Join(root, "clones", "payment-service")
	tmpl := template.Template{
		Defaults: template.Defaults{Ref: "develop"},
		Repos:    map[string]template.Repo{"payment-service": {URL: url, Path: clone}},
		Services: map[string]template.Service{"payment": {Repo: "payment-service"}},
	}

	if _, err := source.Resolve(t.Context(), tmpl, nil, nil, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(clone, ".git")); err != nil {
		t.Fatalf("no clone: %v", err)
	}

	tmpl.Repos["payment-service"] = template.Repo{URL: url, Path: other}

	_, err := source.Resolve(t.Context(), tmpl, nil, nil, "")

	var e *contract.Error
	if !errors.As(err, &e) || e.Code != contract.Conflict {
		t.Fatalf("got %v", err)
	}
}
