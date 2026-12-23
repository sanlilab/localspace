package core_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// secretServices are booking, which reads payment, and customer. Every one reads a secret, and so does the token of
// payment's remote.
const secretServices = `
services:
  booking:
    run: process
    command: "true"
    env: {PAYMENT_TOKEN: "${payment.token}", MAPS_KEY: "${secret:maps/key}"}
  payment:
    run: process
    command: "true"
    port: 3001
    attrs: {token: local}
    env: {STRIPE_KEY: "${secret:stripe/key}"}
    remotes: {staging: {url: "https://payment.example.com", attrs: {token: "${secret:payment/staging}"}}}
  customer: {run: process, command: "true", env: {KEY: "${secret:customer/key}"}}
`

// secretShop is a core with secretServices as template shopping, whose repositories nothing can reach, and its home.
func secretShop(t *testing.T, store contract.Secret) (*core.Core, string) {
	t.Helper()

	i := withProcessEngine()
	do.ProvideNamedValue(i, "secret.file", store)

	return newCoreAt(t, i, "shopping", `
defaults: {ref: develop}
repos: {shop: {url: "https://git.invalid/shop.git"}}
`+inRepo(secretServices))
}

// inRepo is services with each one running from the repository shop.
func inRepo(services string) string {
	return strings.NewReplacer(
		"    run: process\n", "    repo: shop\n    run: process\n", "{run: process,", "{repo: shop, run: process,",
	).Replace(services)
}

// states are the secrets of a check, each as "path status services".
func states(secrets []contract.PlanSecret) string {
	out := make([]string, len(secrets))
	for i, s := range secrets {
		out[i] = s.Path + " " + string(s.Status) + " " + strings.Join(s.UsedBy, "+")
	}

	return strings.Join(out, ", ")
}

func TestCheckSecretsFollowsTheServicesThatRunHere(t *testing.T) {
	t.Parallel()

	c, home := secretShop(t, fakeSecrets{"maps/key": "a-secret-value"})
	before := filesUnder(t, home)
	booking, remote := []string{"booking"}, map[string]string{"payment": "remote:staging"}

	tests := map[string]struct {
		r    contract.NewRequest
		want string
	}{
		"with what it needs": {
			contract.NewRequest{Services: booking, Deps: contract.DepsWith},
			"maps/key ok booking, stripe/key missing payment",
		},
		"alone": {contract.NewRequest{Services: booking, Deps: contract.DepsWithout}, "maps/key ok booking"},
		"with what it needs on a remote": {
			contract.NewRequest{Services: booking, Deps: contract.DepsWith, Picks: remote},
			"maps/key ok booking, payment/staging missing booking",
		},
		"every service": {
			contract.NewRequest{}, "customer/key missing customer, maps/key ok booking, stripe/key missing payment",
		},
	}

	for name, tt := range tests {
		tt.r.Template = "shopping"

		check, err := c.CheckSecrets(t.Context(), tt.r)
		if got := states(check.Secrets); err != nil || got != tt.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, tt.want)
		}

		if failed := check.Failure() != nil; failed != strings.Contains(tt.want, "missing") {
			t.Errorf("%s: failure %v", name, check.Failure())
		}
	}

	_, err := c.CheckSecrets(t.Context(), contract.NewRequest{Template: "shopping", Services: []string{"nope"}})
	if e, ok := errors.AsType[*contract.Error](err); !ok || e.Code != contract.NotFound {
		t.Errorf("an unknown service: %v, want not_found", err)
	}

	if list, _ := c.List(t.Context()); len(list) != 0 || filesUnder(t, home) != before {
		t.Errorf("the check made %d workspaces or wrote files", len(list))
	}
}

// envLikeSecrets lists its secrets by other names than it finds them by, as a store on environment variables does,
// and fails for one of them.
type envLikeSecrets struct{ fakeSecrets }

func (envLikeSecrets) List(context.Context) ([]string, error) { return []string{"maps_key"}, nil }

func (s envLikeSecrets) Resolve(ctx context.Context, path string) (string, error) {
	if path == "stripe/key" {
		return "", errors.New("the session expired")
	}

	return s.fakeSecrets.Resolve(ctx, path)
}

func TestTheStateOfASecretComesFromTheStoreAndNotOnlyFromItsList(t *testing.T) {
	t.Parallel()

	c, _ := secretShop(t, envLikeSecrets{fakeSecrets{"maps/key": "a-secret-value"}})
	r := contract.NewRequest{Template: "shopping"}
	want := "customer/key missing customer, maps/key ok booking, stripe/key unknown payment"
	problem := "the secret store fails: the session expired"

	check, err := c.CheckSecrets(t.Context(), r)
	if got := states(check.Secrets); err != nil || got != want || !slices.Equal(check.Problems, []string{problem}) {
		t.Errorf("check %q with problems %q, %v; want %q", got, check.Problems, err, want)
	}

	p, err := c.Plan(t.Context(), r)
	if got := states(p.Secrets); err != nil || got != want || !slices.Contains(p.Problems, problem) {
		t.Errorf("plan %q with problems %q, %v; want %q", got, p.Problems, err, want)
	}
}

func TestCheckRepoSecretsReadsTheWorktreeAsUpDoes(t *testing.T) {
	t.Parallel()

	c, _ := secretShop(t, fakeSecrets{"maps/key": "a-secret-value"})
	repo := newRepo(t, t.TempDir(), "shop")
	dir := filepath.Join(repo, "sub")
	write(t, filepath.Join(repo, ".localspace.yaml"), secretServices)
	write(t, filepath.Join(dir, "file"), "")

	expect := func(when string, services []string, deps contract.Deps, want string) {
		t.Helper()

		check, err := c.CheckRepoSecrets(t.Context(), dir, services, deps)
		if got := states(check.Secrets); err != nil || got != want || check.Template != "shop" {
			t.Errorf("%s: %q of %s, %v; want %q", when, got, check.Template, err, want)
		}
	}

	booking := []string{"booking"}

	expect("every service", nil, contract.DepsWith,
		"customer/key missing customer, maps/key ok booking, stripe/key missing payment")
	expect("one with what it needs", booking, contract.DepsWith, "maps/key ok booking, stripe/key missing payment")
	expect("one alone", booking, contract.DepsWithout, "maps/key ok booking")

	if list, _ := c.List(t.Context()); len(list) != 0 {
		t.Errorf("the check made %d workspaces", len(list))
	}

	name, err := c.WorkspaceAt(t.Context(), dir, true)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = c.Set(t.Context(), contract.SetRequest{
		Name: name, Picks: map[string]string{"payment": "remote:staging"},
	}); err != nil {
		t.Fatal(err)
	}

	expect("a workspace with payment on a remote", booking, contract.DepsWith,
		"maps/key ok booking, payment/staging missing booking")

	git(t, repo, "checkout", "--quiet", "--detach")
	expect("no branch", booking, contract.DepsWith, "maps/key ok booking, stripe/key missing payment")

	_, err = c.CheckRepoSecrets(t.Context(), dir, []string{"nope"}, contract.DepsWith)
	if e, ok := errors.AsType[*contract.Error](err); !ok || e.Code != contract.NotFound {
		t.Errorf("an unknown service: %v, want not_found", err)
	}

	_, err = c.CheckRepoSecrets(t.Context(), t.TempDir(), nil, contract.DepsWith)
	if e, ok := errors.AsType[*contract.Error](err); !ok || e.Code != contract.Invalid {
		t.Errorf("outside a repository: %v, want invalid", err)
	}
}

// The secrets of an external part are those of the source that a start would take: the backend workspace on the same
// branch, else preprod, which is not asked whether it answers.
func TestCheckSecretsFollowsTheSourceOfAnExternalPart(t *testing.T) {
	t.Parallel()

	preprod := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the check asked preprod")
	}))
	t.Cleanup(preprod.Close)

	root, dir := t.TempDir(), t.TempDir()
	backend, frontend := newRepo(t, root, "backend"), newRepo(t, root, "frontend")
	checkout := filepath.Join(root, "frontend-x")

	git(t, backend, "branch", "feature-x")
	git(t, frontend, "worktree", "add", "--quiet", "-b", "feature-x", checkout)

	writeTemplate(t, dir, "backend", `
defaults: {ref: develop}
repos: {backend: `+backend+`}
services:
  api: {repo: backend, run: process, command: "true", port: 8080, attrs: {key: "${secret:backend/dev}"}}
`)
	writeTemplate(t, dir, "frontend", `
defaults: {ref: develop}
repos: {frontend: `+frontend+`}
external:
  api:
    service: api
    start: true
    from:
      - workspace: {template: backend, ref: same}
      - {name: preprod, url: "`+preprod.URL+`", ready: /health, attrs: {key: "${secret:backend/preprod}"}}
  jobs: {service: api, from: [{workspace: {template: backend, ref: same}}]}
services:
  web: {repo: frontend, run: process, command: "true", env: {KEY: "${api.key}"}}
  worker: {repo: frontend, run: process, command: "true", env: {KEY: "${jobs.key}"}}
`)

	i := withProcessEngine()
	do.ProvideNamedValue[contract.Secret](i, "secret.file", fakeSecrets{})

	c, _ := coreOn(t, i, config.Fixed(config.Settings{Templates: []string{dir}}))
	mustNew(t, c, "back-x", "backend", map[string]string{"api": "feature-x"})

	for ref, want := range map[string]string{
		"develop":   "backend/preprod missing web",
		"feature-x": "backend/dev missing web",
		checkout:    "backend/dev missing web",
	} {
		check, err := c.CheckSecrets(t.Context(), contract.NewRequest{
			Template: "frontend", Services: []string{"web"}, Picks: map[string]string{"web": ref},
		})
		if got := states(check.Secrets); err != nil || got != want || len(check.Problems) > 0 {
			t.Errorf("on %s: %q with problems %q, %v; want %q", ref, got, check.Problems, err, want)
		}
	}

	check, err := c.CheckSecrets(t.Context(), contract.NewRequest{Template: "frontend", Services: []string{"worker"}})
	if err != nil || len(check.Problems) != 1 || check.Failure() == nil {
		t.Errorf("check %+v, %v; want a problem for the part that has no source", check, err)
	}
}
