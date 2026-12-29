package core_test

import (
	"io"
	"io/fs"
	"net"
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

// planCore has payment, whose repository is cloned from a URL and not here yet; booking, which reads payment, a remote
// with a secret attribute and a variable; and customer, which reads a secret of its own. It returns the core's home and
// the directory of the repositories.
func planCore(t *testing.T) (*core.Core, string, string) {
	t.Helper()

	root := t.TempDir()
	booking := newRepo(t, root, "booking")
	newRepo(t, root, "payment")

	if err := os.RemoveAll(filepath.Join(root, "payment")); err != nil {
		t.Fatal(err)
	}

	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", processEngine{})
	do.ProvideNamedValue[contract.Secret](i, "secret.file", fakeSecrets{"stored/key": "a-secret-value"})

	c, home := newCoreAt(t, i, "shopping", `
defaults: {ref: develop}
repos:
  booking: `+booking+`
  payment: {url: "file://`+root+`/payment.git"}
services:
  booking:
    repo: booking
    run: process
    command: "true"
    requires: [{bin: no-such-program-xyz, hint: install it}]
    env:
      PAYMENT_URL: "${payment.internal_url}"
      GEO_KEY: "${geo.api_key}"
      STORED: "${secret:stored/key}"
      REGION: "${env:LO_TEST_PLAN_UNSET}"
  payment: {repo: payment, port: 3001}
  customer: {repo: booking, run: process, command: "true", env: {KEY: "${secret:customer/key}"}}
external:
  geo: {url: "https://geo.example.com", attrs: {api_key: "${secret:geo/key}"}}
`)

	return c, home, root
}

// filesUnder are the paths of every file under dirs with their sizes and times, to tell whether something wrote there.
func filesUnder(t *testing.T, dirs ...string) string {
	t.Helper()

	var out strings.Builder

	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			// SQLite touches its own files to read them.
			if err != nil || strings.Contains(path, "localspace.db") {
				return err
			}

			info, err := d.Info()
			if err != nil {
				return err
			}

			out.WriteString(path + " " + info.ModTime().String() + "\n")

			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	return out.String()
}

func TestPlanTellsWhatIsMissingAndChangesNothing(t *testing.T) {
	t.Parallel()

	c, home, root := planCore(t)
	before := filesUnder(t, home, root)

	p, err := c.Plan(t.Context(), contract.NewRequest{Template: "shopping", Services: []string{"booking", "payment"}})
	if err != nil {
		t.Fatal(err)
	}

	if after := filesUnder(t, home, root); after != before {
		t.Errorf("the plan wrote files:\n%s\nbefore:\n%s", after, before)
	}

	if list, _ := c.List(t.Context()); len(list) != 0 {
		t.Errorf("the plan made %d workspaces", len(list))
	}

	if len(p.Repos) != 2 || p.Repos[0].Clone || !p.Repos[1].Clone || p.Repos[1].Ref != "develop" {
		t.Errorf("repos %+v, want booking here and payment to clone on develop", p.Repos)
	}

	if run := p.Services[1].Run; p.Services[1].Name != "payment" || run != "" {
		t.Errorf("service %+v, want a run that only the clone tells", p.Services[1])
	}

	secrets := map[string]contract.PlanStatus{}
	for _, s := range p.Secrets {
		secrets[s.Path] = s.Status
	}

	if len(secrets) != 2 || secrets["stored/key"] != contract.PlanOK || secrets["geo/key"] != contract.PlanMissing {
		t.Errorf("secrets %v, want stored/key ok, geo/key missing, and not the one of customer", secrets)
	}

	want := []string{
		"booking: no-such-program-xyz is not installed; install it",
		"env LO_TEST_PLAN_UNSET is not set",
		"secret geo/key is not stored: lo secret set geo/key",
	}
	if p.Ready || !slices.Equal(p.Problems, want) {
		t.Errorf("ready %v with problems %q, want %q", p.Ready, p.Problems, want)
	}
}

func TestPlanGoesOnWithoutAServiceThatASelectedOneNeeds(t *testing.T) {
	t.Parallel()

	c, _, _ := planCore(t)

	p, err := c.Plan(t.Context(), contract.NewRequest{Template: "shopping", Services: []string{"booking"}})
	if err != nil {
		t.Fatal(err)
	}

	if len(p.Needs) != 1 || !slices.Equal(p.Needs[0].Needs, []string{"payment"}) || len(p.Repos) != 1 || p.Ready {
		t.Errorf(
			"needs %+v, repos %+v, ready %v; want payment needed and only booking planned",
			p.Needs,
			p.Repos,
			p.Ready,
		)
	}
}

// A start stops at a service that waits for a remote that does not answer. A service that only reads it starts.
func TestPlanTellsOfARemoteThatAServiceWaitsForInVain(t *testing.T) {
	t.Parallel()

	for paymentExtra, ready := range map[string]bool{"": true, "    depends_on: [booking]": false} {
		c, _ := remoteShop(t, "    remotes: {down: {url: \"http://127.0.0.1:1\", ready: /health, attrs: {api_key: k}}}",
			paymentExtra)

		p, err := c.Plan(t.Context(), contract.NewRequest{
			Template: "shopping", Picks: map[string]string{"booking": "remote:down"},
		})
		if err != nil {
			t.Fatal(err)
		}

		if p.Ready != ready || !ready && !strings.HasPrefix(p.Problems[0], "booking does not answer: ") {
			t.Errorf("payment with %q: ready %v with problems %q", paymentExtra, p.Ready, p.Problems)
		}
	}
}

func TestPlanIsReadyWhenNothingIsMissing(t *testing.T) {
	t.Parallel()

	c, _, _ := backendCore(t)

	p, err := c.Plan(t.Context(), contract.NewRequest{Template: "shopping", Services: []string{"report", "settings"}})
	if err != nil {
		t.Fatal(err)
	}

	if !p.Ready || len(p.Repos) != 2 || p.Services[0].Name != "geo" || p.Services[0].Remote == nil {
		t.Errorf("plan %+v, want it ready, with geo on its remote and no repository of it", p)
	}
}

// Origin may have branches that this machine did not fetch, and may have lost ones that it did.
func TestPlanAsksOriginForItsBranches(t *testing.T) {
	t.Parallel()

	c, _, root := planCore(t)
	other := filepath.Join(root, "other")

	git(t, root, "clone", "--quiet", filepath.Join(root, "booking.git"), other)
	git(t, other, "push", "--quiet", "origin", "develop:feature/ABC-1")

	r := contract.NewRequest{Template: "shopping", Services: []string{"customer"}, Match: "ABC-1"}

	p, err := c.Plan(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}

	if got := p.Repos[0]; got.Ref != "feature/ABC-1" || got.Location != contract.OnOrigin || got.Problem != "" {
		t.Errorf("repo %+v, want the branch that only origin has", got)
	}

	git(t, filepath.Join(root, "booking"), "fetch", "--quiet", "origin")
	git(t, other, "push", "--quiet", "origin", ":feature/ABC-1")

	r.Match, r.Picks = "", map[string]string{"booking": "feature/ABC-1"}

	if p, err = c.Plan(t.Context(), r); err != nil {
		t.Fatal(err)
	}

	if p.Repos[0].Problem == "" || p.Ready {
		t.Errorf("repo %+v, want a problem for the branch that origin lost", p.Repos[0])
	}
}

func TestPlanChecksTheNameWhenItHasOne(t *testing.T) {
	t.Parallel()

	c, _, _ := backendCore(t)
	r := contract.NewRequest{Name: "ws-a", Template: "shopping", Services: []string{"report", "settings"}}

	p, err := c.Plan(t.Context(), r)
	if err != nil || !p.Ready {
		t.Fatalf("plan %+v, %v; want a free name to be no problem", p, err)
	}

	if _, err = c.New(t.Context(), r); err != nil {
		t.Fatal(err)
	}

	if p, err = c.Plan(t.Context(), r); err != nil || len(p.Problems) != 1 ||
		!strings.HasPrefix(p.Problems[0], "workspace ws-a exists: ") {
		t.Errorf("problems %q, %v; want the taken name", p.Problems, err)
	}

	r.Name = "not a name!"
	if _, err = c.Plan(t.Context(), r); err == nil {
		t.Error("an invalid name must be refused as lo new does")
	}
}

// An origin that takes the connection and never answers is a problem of its repository, and nothing goes on asking it.
func TestPlanDoesNotWaitForAnOriginThatDoesNotAnswer(t *testing.T) {
	t.Parallel()

	silent, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = silent.Close() })

	url := "http://" + silent.Addr().String() + "/payment.git"
	c := newCore(t, withProcessEngine(), "shopping", `
defaults: {ref: develop}
repos: {payment: {url: "`+url+`"}}
services: {payment: {repo: payment, run: process, command: "true"}}
`)
	c.SetOriginWait(time.Second)

	p, err := c.Plan(t.Context(), contract.NewRequest{Template: "shopping"})
	if want := []string{"repo payment: " + url + " does not answer"}; err != nil || !slices.Equal(p.Problems, want) {
		t.Fatalf("problems %q, %v; want %q", p.Problems, err, want)
	}

	deadline := time.Now().Add(5 * time.Second)
	_ = silent.SetDeadline(deadline)

	conn, err := silent.Accept()
	if err != nil {
		t.Fatal(err)
	}

	_ = conn.SetReadDeadline(deadline)

	if _, err = io.Copy(io.Discard, conn); err != nil {
		t.Errorf("a program of git still waits for origin: %v", err)
	}
}
