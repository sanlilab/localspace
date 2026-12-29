package core_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// gainCore has workspace shop-a, which runs, of a template that has only booking. It returns the directory of the
// repositories, and gain, which adds services to the template: payment, from a repository of its own, geo, which runs
// on a remote by default, and orders, from the repository of booking. It gives booking more fields.
func gainCore(t *testing.T, r contract.NewRequest) (*core.Core, *crashEngine, string, func(more string)) {
	t.Helper()

	engine := &crashEngine{up: map[string]bool{}, starts: map[string]int{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	root := t.TempDir()

	yaml := fmt.Sprintf("defaults: {ref: develop}\nrepos: {booking: %s, payment: %s, geo: %s}\nservices:\n",
		newRepo(t, root, "booking"), newRepo(t, root, "payment"), newRepo(t, root, "geo"))
	booking := `  booking: {repo: booking, run: process, command: "true"%s}` + "\n"
	c, _, file := newCoreOnFile(t, i, "shopping", yaml+fmt.Sprintf(booking, ""))
	newAndUp(t, c, r)

	return c, engine, root, func(more string) {
		write(t, filepath.Join(filepath.Dir(file), "templates", "shopping", "localspace.yaml"),
			yaml+fmt.Sprintf(booking, more)+`
  payment: {repo: payment, run: process, command: "true", port: 3001, ready: "true"}
  orders: {repo: booking, run: process, command: "true"}
  geo:
    repo: geo
    run: process
    command: "true"
    port: 3002
    ready: "true"
    default: staging
    remotes: {staging: {url: "https://geo.example.com"}}
`)
	}
}

func sourceIn(ws contract.Workspace, repo string) contract.Source {
	i := slices.IndexFunc(ws.Sources, func(s contract.Source) bool { return s.Repo == repo })
	if i < 0 {
		return contract.Source{}
	}

	return ws.Sources[i]
}

func TestAStartPlacesWhatTheTemplateGainedAsNewDoes(t *testing.T) {
	t.Parallel()

	starts := map[string]func(*core.Core) (contract.UpResult, error){
		"up": func(c *core.Core) (contract.UpResult, error) {
			return c.Up(t.Context(), contract.UpRequest{Name: "shop-a"})
		},
		"restart": func(c *core.Core) (contract.UpResult, error) {
			return c.Restart(t.Context(), contract.UpRequest{Name: "shop-a"})
		},
	}

	for name, start := range starts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c, engine, _, gain := gainCore(t, contract.NewRequest{})
			gain("")

			res, err := start(c)
			if err != nil {
				t.Fatal(err)
			}

			checkPlaced(t, res.Workspace)

			if engine.startsOf("geo") != 0 || engine.startsOf("payment") != 1 {
				t.Errorf("geo started %d times and payment %d", engine.startsOf("geo"), engine.startsOf("payment"))
			}
		})
	}
}

// checkPlaced checks that ws has everything that gain adds, where lo new puts it.
func checkPlaced(t *testing.T, ws contract.Workspace) {
	t.Helper()

	services, repos := has(ws)
	if services != "booking geo orders payment" || repos != "booking payment" {
		t.Errorf("services %q from repositories %q", services, repos)
	}

	if src := sourceIn(ws, "payment"); src.Path == "" || src.Ref != "develop" {
		t.Errorf("source of payment %+v, want a worktree of develop", src)
	}

	if src := sourceIn(ws, "booking"); strings.Join(src.Services, " ") != "booking orders" {
		t.Errorf("services of repository booking %q", src.Services)
	}

	if geoRuns(ws) != "staging" {
		t.Errorf("geo runs on %s", geoRuns(ws))
	}

	// What comes later still joins: the workspace has all of its template, not a selection.
	if len(ws.Absent) != 0 {
		t.Errorf("the workspace leaves out %q", ws.Absent)
	}
}

func TestAStartOfOneServiceNeedsNoRepositoryOfAnotherThatIsNew(t *testing.T) {
	t.Parallel()

	c, engine, root, gain := gainCore(t, contract.NewRequest{})
	gain("")

	if err := os.Rename(filepath.Join(root, "payment"), filepath.Join(root, "away")); err != nil {
		t.Fatal(err)
	}

	one := contract.UpRequest{Name: "shop-a", Services: []string{"booking"}}

	res, err := c.Up(t.Context(), one)
	if services, _ := has(res.Workspace); err != nil || services != "booking" {
		t.Fatalf("services %q, %v", services, err)
	}

	// A restart that cannot place the new service stops nothing.
	if _, err = c.Restart(t.Context(), contract.UpRequest{Name: "shop-a"}); err == nil ||
		!strings.Contains(err.Error(), "payment") {
		t.Fatalf("error %v, want one about payment", err)
	}

	ws, err := c.Get(t.Context(), "shop-a")
	if err != nil || ws.Services[0].Status != contract.UnitRunning || engine.startsOf("booking") != 1 {
		t.Errorf("booking is %s, %v", ws.Services[0].Status, err)
	}

	if err = os.Rename(filepath.Join(root, "away"), filepath.Join(root, "payment")); err != nil {
		t.Fatal(err)
	}

	if res = up(t, c); sourceIn(res.Workspace, "payment").Path == "" {
		t.Errorf("sources %+v, want one of payment", res.Workspace.Sources)
	}
}

func TestAStartPlacesTheNewServiceThatTheNamedOneReads(t *testing.T) {
	t.Parallel()

	c, _, _, gain := gainCore(t, contract.NewRequest{})
	gain(`, env: {PAYMENT_URL: "${payment.internal_url}", GEO_URL: "${geo.internal_url}"}`)

	res, err := c.Restart(t.Context(), contract.UpRequest{Name: "shop-a", Services: []string{"booking"}})
	if err != nil || len(res.Failed) != 0 {
		t.Fatalf("failed %q, %v", res.Failed, err)
	}

	services, repos := has(res.Workspace)
	if services != "booking geo payment" || repos != "booking payment" || geoRuns(res.Workspace) != "staging" {
		t.Errorf("services %q from repositories %q, geo on %s", services, repos, geoRuns(res.Workspace))
	}
}

func TestAServiceThatIsNewAndNamedRunsHere(t *testing.T) {
	t.Parallel()

	c, engine, _, gain := gainCore(t, contract.NewRequest{})
	gain("")

	res, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a", Services: []string{"geo"}})
	if err != nil || geoRuns(res.Workspace) != "here" || engine.startsOf("geo") != 1 ||
		sourceIn(res.Workspace, "geo").Path == "" {
		t.Errorf("geo runs on %s from %+v, %v", geoRuns(res.Workspace), res.Workspace.Sources, err)
	}

	// The next start of all leaves it here.
	if res = up(t, c); geoRuns(res.Workspace) != "here" {
		t.Errorf("geo runs on %s", geoRuns(res.Workspace))
	}
}

func TestSetPlacesAServiceThatIsNew(t *testing.T) {
	t.Parallel()

	c, engine, root, gain := gainCore(t, contract.NewRequest{})
	pushBranch(t, filepath.Join(root, "payment"), "feature")
	pushBranch(t, filepath.Join(root, "booking"), "feature")
	gain("")

	res, err := c.Set(t.Context(), contract.SetRequest{Name: "shop-a", Picks: map[string]string{"booking": "feature"}})
	if services, _ := has(res.Workspace); err != nil || services != "booking orders" {
		t.Fatalf("services %q, %v; a switch of repository booking adds what runs from it", services, err)
	}

	res, err = c.Set(t.Context(), contract.SetRequest{Name: "shop-a", Picks: map[string]string{"payment": "feature"}})
	if err != nil || sourceIn(res.Workspace, "payment").Ref != "feature" || engine.startsOf("payment") != 0 {
		t.Fatalf("sources %+v, %v", res.Workspace.Sources, err)
	}

	ws := up(t, c).Workspace
	if sourceIn(ws, "payment").Ref != "feature" || geoRuns(ws) != "staging" {
		t.Errorf("sources %+v, geo on %s", ws.Sources, geoRuns(ws))
	}
}

func TestASelectionDoesNotGainServices(t *testing.T) {
	t.Parallel()

	c, _, _, gain := gainCore(t, contract.NewRequest{Services: []string{"booking"}})
	gain("")

	res := up(t, c)
	if services, _ := has(res.Workspace); services != "booking" ||
		strings.Join(res.Workspace.Absent, " ") != "geo orders payment" {
		t.Errorf("services %q, absent %q", services, res.Workspace.Absent)
	}
}

func TestAServiceThatMovesToANewRepositoryRunsFromIt(t *testing.T) {
	t.Parallel()

	engine := &crashEngine{up: map[string]bool{}, starts: map[string]int{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	root := t.TempDir()
	yaml := fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking: %s, payment: %s}
services:
  booking: {repo: booking, run: process, command: "true"}
  payment:
    run: process
    command: "true"
`, newRepo(t, root, "booking"), newRepo(t, root, "payment"))
	c, _, file := newCoreOnFile(t, i, "shopping", yaml+"    repo: booking\n")
	newAndUp(t, c, contract.NewRequest{})

	write(t, filepath.Join(filepath.Dir(file), "templates", "shopping", "localspace.yaml"), yaml+`    repo: payment
    default: staging
    remotes: {staging: {url: "https://payment.example.com"}}
`)

	// It ran here before, so the default remote does not take it away.
	ws := up(t, c).Workspace
	if src := sourceIn(ws, "payment"); src.Path == "" || ws.Services[1].Remote != nil {
		t.Errorf("payment runs from %+v, on remote %+v", src, ws.Services[1].Remote)
	}
}
