package core_test

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// backendCore has payment, which reads user, which waits for audit; settings, which needs nothing; and report, which
// reads geo, whose template default is a remote. Each runs from a repository of its own. It also returns the
// directory of the repositories.
func backendCore(t *testing.T) (*core.Core, *crashEngine, string) {
	t.Helper()

	engine := &crashEngine{up: map[string]bool{}, starts: map[string]int{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	root := t.TempDir()

	var repos strings.Builder
	for _, name := range []string{"payment", "user", "audit", "settings", "report", "geo"} {
		fmt.Fprintf(&repos, "  %s: %s\n", name, newRepo(t, root, name))
	}

	return newCore(t, i, "shopping", `
defaults: {ref: develop}
repos:
`+repos.String()+`
services:
  payment:
    repo: payment
    run: process
    command: "true"
    env: {USER_URL: "${user.internal_url}/v1", LEVEL: debug}
  user: {repo: user, run: process, command: "true", port: 3001, ready: "true", depends_on: [audit]}
  audit: {repo: audit, run: process, command: "true"}
  settings: {repo: settings, run: process, command: "true"}
  report: {repo: report, run: process, command: "true", env: {GEO_URL: "${geo.internal_url}"}}
  geo:
    repo: geo
    run: process
    command: "true"
    port: 3002
    ready: "true"
    default: staging
    remotes: {staging: {url: "https://geo.example.com"}}
`), engine, root
}

func has(ws contract.Workspace) (string, string) {
	var services, repos []string
	for _, s := range ws.Services {
		services = append(services, s.Name)
	}

	for _, s := range ws.Sources {
		repos = append(repos, s.Repo)
	}

	return strings.Join(services, " "), strings.Join(slices.Sorted(slices.Values(repos)), " ")
}

func TestNewGetsOnlyTheSelectedServices(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		services        []string
		picks           map[string]string
		deps            contract.Deps
		services2, repo string
	}{
		"one that needs nothing": {services: []string{"settings"}, services2: "settings", repo: "settings"},
		"with what it needs, and what that needs": {
			services: []string{"payment"}, deps: contract.DepsWith,
			services2: "audit payment user", repo: "audit payment user",
		},
		"without what it needs": {
			services: []string{"payment"}, deps: contract.DepsWithout, services2: "payment", repo: "payment",
		},
		"what it needs on a remote": {
			services: []string{"payment"}, picks: map[string]string{"user": "https://user.example.com"},
			services2: "payment user", repo: "payment",
		},
		"what it needs on the default remote": {
			services: []string{"report"}, services2: "geo report", repo: "report",
		},
		"none selected": {
			services2: "audit geo payment report settings user", repo: "audit payment report settings user",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c, _, root := backendCore(t)

			// A repository that the workspace must not have is not there to read.
			for _, repo := range []string{"payment", "user", "audit", "settings", "report", "geo"} {
				if !slices.Contains(strings.Fields(tt.repo), repo) {
					if err := os.RemoveAll(root + "/" + repo); err != nil {
						t.Fatal(err)
					}
				}
			}

			res := newAndUp(t, c, contract.NewRequest{Services: tt.services, Picks: tt.picks, Deps: tt.deps})

			if services, repos := has(res.Workspace); services != tt.services2 || repos != tt.repo {
				t.Errorf("services %q from repos %q, want %q from %q", services, repos, tt.services2, tt.repo)
			}

			if len(res.Failed) > 0 {
				t.Errorf("failed: %v", res.Failed)
			}
		})
	}
}

func TestNewRefusesASelectionThatNeedsMore(t *testing.T) {
	t.Parallel()

	c, _, _ := backendCore(t)

	// A pick names payment too, which must not tell twice what it needs.
	_, err := c.New(t.Context(), contract.NewRequest{
		Name: "shop-a", Template: "shopping", Services: []string{"payment"},
		Picks: map[string]string{"payment": "develop"},
	})

	needs, ok := errors.AsType[*contract.NeedsError](err)
	if !ok || needs.Reason() != "payment needs user" || !slices.Equal(needs.Add, []string{"audit", "user"}) {
		t.Fatalf("New: %v, want a refusal that names user, and audit with it", err)
	}

	if list, _ := c.List(t.Context()); len(list) != 0 {
		t.Errorf("the refusal left %d workspaces", len(list))
	}
}

func TestAServiceStartsWithoutTheOneItsWorkspaceLeavesOutUntilUpAddsIt(t *testing.T) {
	t.Parallel()

	c, engine, _ := backendCore(t)

	res := newAndUp(t, c, contract.NewRequest{Services: []string{"payment"}, Deps: contract.DepsWithout})
	want := "payment starts without user, so it has no USER_URL"
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], want) {
		t.Errorf("warnings %q", res.Warnings)
	}

	if !slices.Equal(res.Workspace.Absent, []string{"audit", "geo", "report", "settings", "user"}) {
		t.Errorf("absent %q", res.Workspace.Absent)
	}

	if _, err := c.Restart(t.Context(), contract.UpRequest{Name: "shop-a", Services: []string{"user"}}); err == nil {
		t.Error("restarted a service that the workspace does not have")
	}

	add := contract.UpRequest{Name: "shop-a", Services: []string{"user"}}

	if _, err := c.Up(t.Context(), add); err == nil {
		t.Error("up added user, which needs audit, without a word")
	}

	add.Deps = contract.DepsWith

	res, err := c.Up(t.Context(), add)
	if err != nil {
		t.Fatal(err)
	}

	if services, repos := has(res.Workspace); services != "audit payment user" || repos != "audit payment user" {
		t.Errorf("services %q from repos %q after user joined", services, repos)
	}

	for name, want := range map[string]int{"payment": 1, "user": 1, "audit": 1} {
		if got := engine.startsOf(name); got != want {
			t.Errorf("%s started %d times, want %d", name, got, want)
		}
	}

	i := slices.IndexFunc(res.Workspace.Services, func(s contract.ServiceState) bool { return s.Name == "payment" })
	if got := contract.ChangedFields(res.Workspace.Services[i].Changes); !strings.Contains(got, "env.USER_URL") {
		t.Errorf("changes of the running payment %q, want the variable it now gets", got)
	}
}

// The template has api and files. A person who names one must hear that the workspace does not use it.
func TestWhatNoServiceOfAWorkspaceUsesCannotChange(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, map[string]string{
		"frontend": "resources: {files: {kind: volume}}\n",
		"settings": `, env: {FILES: "${files.name}"}`,
	})
	staging := map[string]string{"api": "remote:staging"}

	refused := func(name string, err error) {
		if err == nil || err.Error() != "no service of the workspace uses "+name {
			t.Errorf("a request for %s: %v", name, err)
		}
	}

	_, err := c.New(t.Context(), contract.NewRequest{
		Name: "shop-a", Template: "frontend", Services: []string{"settings"}, Picks: staging,
	})
	refused("api", err)

	_, err = c.New(t.Context(), contract.NewRequest{
		Name: "shop-a", Template: "frontend", Services: []string{"storefront"},
		Isolation: map[string]contract.Isolation{"files": contract.Instance},
	})
	refused("files", err)

	mustNewIn(t, c, contract.NewRequest{Name: "shop-a", Template: "frontend", Services: []string{"settings"}})

	_, err = c.Set(t.Context(), contract.SetRequest{Name: "shop-a", Picks: staging})
	refused("api", err)
}

func TestUpStartsWhatJoinsForAnAddedService(t *testing.T) {
	t.Parallel()

	c, engine, _ := backendCore(t)
	newAndUp(t, c, contract.NewRequest{Services: []string{"settings"}})

	add := contract.UpRequest{Name: "shop-a", Services: []string{"payment"}, Deps: contract.DepsWith}
	if _, err := c.Up(t.Context(), add); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"settings", "payment", "user", "audit"} {
		if got := engine.startsOf(name); got != 1 {
			t.Errorf("%s started %d times, want 1", name, got)
		}
	}
}

// geoRuns is where geo of ws runs: here, or the name of its remote.
func geoRuns(ws contract.Workspace) string {
	for _, s := range ws.Services {
		if s.Name == "geo" && s.Remote != nil {
			return s.Remote.Name
		} else if s.Name == "geo" {
			return "here"
		}
	}

	return "not in the workspace"
}

// Who names a service wants to work on it. One that only comes along stays on the default remote of the template.
func TestAServiceSelectedByNameRunsHere(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		r    contract.NewRequest
		want string
	}{
		"named":                {contract.NewRequest{Services: []string{"geo"}}, "here"},
		"named with another":   {contract.NewRequest{Services: []string{"report", "geo"}}, "here"},
		"needed by the named":  {contract.NewRequest{Services: []string{"report"}}, "staging"},
		"none named":           {contract.NewRequest{}, "staging"},
		"named, with a branch": {contract.NewRequest{Services: []string{"geo"}, Match: "ABC-123"}, "here"},
		"named, with a remote": {
			contract.NewRequest{
				Services: []string{"geo"},
				Picks:    map[string]string{"geo": "remote:staging"},
			},
			"staging",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c, engine, root := backendCore(t)
			pushBranch(t, root+"/geo", "feature/ABC-123")

			res := newAndUp(t, c, tt.r)
			if got := geoRuns(res.Workspace); got != tt.want {
				t.Errorf("geo runs on %s, want %s", got, tt.want)
			}

			if started := engine.startsOf("geo") == 1; started != (tt.want == "here") {
				t.Errorf("geo started: %v", started)
			}

			at := slices.IndexFunc(res.Workspace.Sources, func(s contract.Source) bool { return s.Repo == "geo" })
			if tt.r.Match != "" && (at < 0 || res.Workspace.Sources[at].Ref != "feature/ABC-123") {
				t.Errorf("sources %+v, want the branch of the match", res.Workspace.Sources)
			}
		})
	}
}

func TestUpRunsAServiceHereThatItAddsByName(t *testing.T) {
	t.Parallel()

	c, engine, _ := backendCore(t)
	newAndUp(t, c, contract.NewRequest{Services: []string{"settings"}})

	res, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a", Services: []string{"geo"}})
	if err != nil || geoRuns(res.Workspace) != "here" || engine.startsOf("geo") != 1 {
		t.Errorf("geo runs on %s, %v", geoRuns(res.Workspace), err)
	}

	// The workspace has this one already, on its remote, so the name selects it for the start and does not move it.
	c, engine, _ = backendCore(t)
	newAndUp(t, c, contract.NewRequest{Services: []string{"report"}})

	res, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-a", Services: []string{"geo"}})
	if err != nil || geoRuns(res.Workspace) != "staging" || engine.startsOf("geo") != 0 {
		t.Errorf("geo runs on %s, %v", geoRuns(res.Workspace), err)
	}
}

func TestSetAddsAServiceOnABranch(t *testing.T) {
	t.Parallel()

	c, engine, root := backendCore(t)
	pushBranch(t, root+"/settings", "feature")
	newAndUp(t, c, contract.NewRequest{Services: []string{"audit"}})

	res, err := c.Set(t.Context(), contract.SetRequest{Name: "shop-a", Picks: map[string]string{"settings": "feature"}})
	if err != nil {
		t.Fatal(err)
	}

	services, _ := has(res.Workspace)
	i := slices.IndexFunc(res.Workspace.Sources, func(s contract.Source) bool { return s.Repo == "settings" })

	if services != "audit settings" || i < 0 || res.Workspace.Sources[i].Ref != "feature" {
		t.Errorf("services %q, sources %+v", services, res.Workspace.Sources)
	}

	if got := engine.startsOf("settings"); got != 0 {
		t.Errorf("set started the service it added %d times", got)
	}

	if up(t, c); engine.startsOf("settings") != 1 || engine.startsOf("audit") != 1 {
		t.Errorf(
			"after up settings started %d times and audit %d",
			engine.startsOf("settings"),
			engine.startsOf("audit"),
		)
	}
}
