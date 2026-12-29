package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/modules/cli"
)

// checkoutCore is a core whose profile checkout makes shop-a-backend and shop-a-frontend. It asks for a domain and for
// more memory, as long as the request does not allow each.
type checkoutCore struct {
	contract.Core

	// failed are the units of the backend that do not start, and refused is an error that no answer lifts.
	failed  []string
	refused error
	// newDomain is set when the backend got a domain after lo new, so that the start asks for it first.
	newDomain bool
	// sources are those of the workspace that New makes.
	sources []contract.Source
	// list are the workspaces, in place of two in context shop-a and shop-b, when set.
	list []contract.Workspace
	// absent are the services that the workspace of Get and of Plan does not have.
	absent []string
	// profiles are in place of checkout and returns, when set.
	profiles []contract.Profile

	profile, context string
	news             []contract.NewRequest
	ups              []contract.UpRequest
}

func (c *checkoutCore) Profiles(context.Context) ([]contract.Profile, error) {
	if c.profiles != nil {
		return c.profiles, nil
	}

	return []contract.Profile{
		{Name: "checkout", Templates: []contract.ProfileTemplate{
			{Template: "backend", Services: []string{"booking", "payment"}},
			{Template: "frontend", Services: []string{"storefront"}},
		}},
		{Name: "returns", Templates: []contract.ProfileTemplate{{Template: "backend", Services: []string{"orders"}}}},
	}, nil
}

func (c *checkoutCore) Profile(ctx context.Context, name string) (contract.Profile, error) {
	all, _ := c.Profiles(ctx)

	at := slices.IndexFunc(all, func(p contract.Profile) bool { return p.Name == name })
	if at < 0 {
		return contract.Profile{}, contract.Errorf(contract.NotFound, "no profile %q", name)
	}

	p := all[at]
	if c.profiles != nil {
		return p, nil
	}

	p.Templates[0].Needs = []contract.ProfileNeed{
		{Name: "customer", Kind: "service", Remote: "staging", By: []string{"booking"}},
		{Name: "shop-db", Kind: "postgres", By: []string{"booking", "payment"}},
	}

	return p, nil
}

func needsDomain() error {
	return contract.Errorf(contract.Conflict, "%w",
		&contract.DomainsError{Template: "backend", Domains: []string{"api.shop.test"}})
}

func (c *checkoutCore) NewFromProfile(
	_ context.Context,
	profile string,
	r contract.NewRequest,
) ([]contract.Workspace, error) {
	c.profile = profile
	c.news = append(c.news, r)

	if !r.AllowDomains {
		return nil, needsDomain()
	}

	return []contract.Workspace{
		{Name: "shop-a-backend", Context: "shop-a", Absent: []string{"settings"}},
		{Name: "shop-a-frontend", Context: "shop-a"},
	}, nil
}

func (c *checkoutCore) UpContext(
	_ context.Context,
	devContext string,
	r contract.UpRequest,
) ([]contract.UpResult, error) {
	c.context = devContext
	c.ups = append(c.ups, r)

	switch {
	case c.refused != nil:
		return nil, c.refused
	case c.newDomain && !r.AllowDomains:
		return nil, needsDomain()
	case !r.Anyway:
		return nil, contract.Errorf(contract.Conflict, "%w",
			&contract.ShortError{Need: contract.StartNeed{Reason: "backend uses 3GiB"}})
	}

	return []contract.UpResult{
		{Workspace: contract.Workspace{Name: "shop-a-backend", Absent: []string{"settings"}}, Failed: c.failed},
		{Workspace: contract.Workspace{Name: "shop-a-frontend"}},
	}, nil
}

func (c *checkoutCore) DownContext(_ context.Context, devContext string, force bool) ([]contract.Workspace, error) {
	if devContext != "shop-a" || !force {
		return nil, contract.Errorf(contract.Conflict, "shop-b uses context %s", devContext)
	}

	return []contract.Workspace{{Name: "shop-a-backend"}, {Name: "shop-a-frontend"}}, nil
}

func (c *checkoutCore) List(context.Context) ([]contract.Workspace, error) {
	if c.list != nil {
		return c.list, nil
	}

	return []contract.Workspace{
		{Name: "shop-a-backend", Context: "shop-a"},
		{Name: "shop-a-frontend", Context: "shop-a"},
		{Name: "shop-b"},
	}, nil
}

func (c *checkoutCore) New(_ context.Context, r contract.NewRequest) (contract.Workspace, error) {
	return contract.Workspace{Name: r.Name, Sources: c.sources}, nil
}

func (c *checkoutCore) Up(_ context.Context, r contract.UpRequest) (contract.UpResult, error) {
	return contract.UpResult{Workspace: contract.Workspace{Name: r.Name}, Failed: []string{}}, nil
}

// Name implements [kernel.Module].
func (*checkoutCore) Name() string { return contract.CoreService }

// Register implements [kernel.Module].
func (c *checkoutCore) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Core](r.Injector(), contract.CoreService, c)

	return nil
}

// run runs the command line args on c with the given input, and returns the exit code, the output and the errors.
func run(t *testing.T, c *checkoutCore, in io.Reader, args ...string) (int, string, string) {
	t.Helper()

	var out, errOut bytes.Buffer

	k, err := kernel.New(kernel.Options{Stdin: in, Stdout: &out, Stderr: &errOut}, cli.Module{}, c)
	if err != nil {
		t.Fatal(err)
	}

	code := k.Run(t.Context(), args)

	return code, out.String(), errOut.String()
}

// typing is a terminal at which a person types the given lines.
func typing(t *testing.T, lines ...string) *os.File {
	t.Helper()

	keyboard, terminal, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip("this system has no pseudoterminals")
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = terminal.Close()
		_ = keyboard.Close()
	})

	for _, line := range lines {
		if _, err = keyboard.WriteString(line + "\n"); err != nil {
			t.Fatal(err)
		}
	}

	return terminal
}

func TestNewAsksForAllTheWorkspacesOfAProfileAndStartsThem(t *testing.T) {
	t.Parallel()

	c := &checkoutCore{}

	code, out, errOut := run(t, c, typing(t, "y", "y"), "new", "shop-a", "--profile", "checkout", "--up")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}

	if c.profile != "checkout" || c.context != "shop-a" {
		t.Errorf("made profile %q and started context %q", c.profile, c.context)
	}

	if last := c.news[len(c.news)-1]; len(c.news) != 2 || last.Name != "shop-a" || last.Deps != contract.DepsAsk {
		t.Errorf("asked the core for %+v", c.news)
	}

	if len(c.ups) != 2 || !c.ups[1].Anyway || c.ups[1].AllowDomains {
		t.Errorf("starts %+v: the answer about the memory must hold, and approve no domain", c.ups)
	}

	if !strings.Contains(out, "shop-a-backend") || !strings.Contains(out, "shop-a-frontend") {
		t.Errorf("printed %q", out)
	}

	if strings.Count(out, "settings") != 1 || !strings.Contains(out, "\n  not added: settings\n") {
		t.Errorf("the service that the profile leaves out is not on one line: %q", out)
	}
}

func TestAStartAsksUntilNothingIsRefused(t *testing.T) {
	t.Parallel()

	c := &checkoutCore{newDomain: true}

	code, _, errOut := run(t, c, typing(t, "y", "y"), "up", "--context", "shop-a")
	if last := c.ups[len(c.ups)-1]; code != 0 || len(c.ups) != 3 || !last.AllowDomains || !last.Anyway {
		t.Errorf("exit %d after the starts %+v: %s", code, c.ups, errOut)
	}
}

// Without a word about it, the person would make the workspaces again, which the core refuses.
func TestNewSaysWhatItMadeWhenTheStartIsRefused(t *testing.T) {
	t.Parallel()

	c := &checkoutCore{refused: contract.Errorf(contract.Unavailable, "shop-a-backend: node is missing")}

	code, _, errOut := run(t, c, nil, "new", "shop-a", "--profile", "checkout", "--up", "--yes")
	if code != 1 || !strings.Contains(errOut, "made shop-a-backend and shop-a-frontend") ||
		!strings.Contains(errOut, "lo up --context shop-a") || !strings.Contains(errOut, "node is missing") {
		t.Errorf("exit %d: %s", code, errOut)
	}
}

// A script reads one workspace as an object, as before, and those of a profile or a context as a list.
func TestSeveralWorkspacesAreAListInJSON(t *testing.T) {
	t.Parallel()

	type workspace struct{ Name string }

	type start struct{ Workspace workspace }

	tests := map[string]struct {
		args       []string
		into, want any
	}{
		"new": {
			[]string{"new", "shop-a", "--template", "backend"},
			&workspace{}, &workspace{"shop-a"},
		},
		"new and up": {
			[]string{"new", "shop-a", "--template", "backend", "--up"},
			&start{}, &start{workspace{"shop-a"}},
		},
		"new of a profile": {
			[]string{"new", "shop-a", "--profile", "checkout", "--yes"},
			&[]workspace{}, &[]workspace{{"shop-a-backend"}, {"shop-a-frontend"}},
		},
		"up of a context": {
			[]string{"up", "--context", "shop-a", "--yes"},
			&[]start{}, &[]start{{workspace{"shop-a-backend"}}, {workspace{"shop-a-frontend"}}},
		},
		"down of a context": {
			[]string{"down", "--context", "shop-a", "--force"},
			&[]workspace{}, &[]workspace{{"shop-a-backend"}, {"shop-a-frontend"}},
		},
		"the profiles": {
			[]string{"profiles"},
			&[]workspace{}, &[]workspace{{"checkout"}, {"returns"}},
		},
		"one profile": {
			[]string{"profiles", "checkout"},
			&[]workspace{}, &[]workspace{{"checkout"}},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			code, out, errOut := run(t, &checkoutCore{}, nil, append(tt.args, "--json")...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, errOut)
			}

			if err := json.Unmarshal([]byte(out), tt.into); err != nil || !reflect.DeepEqual(tt.into, tt.want) {
				t.Errorf("read %+v (%v), want %+v from %s", tt.into, err, tt.want, out)
			}
		})
	}
}

func TestAFailedUnitOfAContextIsNamedWithItsWorkspace(t *testing.T) {
	t.Parallel()

	code, out, errOut := run(t, &checkoutCore{failed: []string{"payment"}}, nil, "up", "--context", "shop-a", "--yes")
	if code != 1 || !strings.Contains(errOut, "1 units failed: shop-a-backend/payment") ||
		!strings.Contains(out, "lo logs shop-a-backend payment") {
		t.Errorf("exit %d: %s%s", code, out, errOut)
	}
}

func TestAContextStandsInPlaceOfAWorkspace(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"up", "shop-a", "--context", "shop-a"},
		{"up", "--context", "shop-a", "--service", "booking"},
		{"up", "--context", "shop-a", "--env", "booking.LEVEL=debug"},
		{"down", "shop-a", "--context", "shop-a"},
		{"down", "--context", "shop-a", "--service", "booking"},
		{"new", "shop-a"},
		{"new", "shop-a", "--template", "backend", "--profile", "checkout"},
	} {
		c := &checkoutCore{}
		if code, _, errOut := run(t, c, nil, args...); code != 2 || len(c.news)+len(c.ups) > 0 {
			t.Errorf("%v: exit %d, %s", args, code, errOut)
		}
	}
}

// lo up --context "$TICKET" with an unset variable must not start the workspace of the current directory.
func TestAnEmptyContextIsStillAContext(t *testing.T) {
	t.Parallel()

	c := &checkoutCore{context: "none yet", refused: errors.New("no workspace in context")}
	if code, _, _ := run(t, c, nil, "up", "--context", ""); code != 1 || c.context != "" {
		t.Errorf("exit %d after a start of context %q", code, c.context)
	}
}

// lo profiles is where a person looks before lo new, which tells how to go on after it.
func TestTheTextLeadsFromTheProfilesToTheStart(t *testing.T) {
	t.Parallel()

	for args, want := range map[string]string{
		"profiles": `PROFILE   TEMPLATE  SERVICES
checkout  backend   booking, payment
checkout  frontend  storefront
returns   backend   orders
`,
		"profiles checkout": `TEMPLATE  NAME        KIND      WHERE           NEEDED BY
backend   booking     service   here            -
backend   payment     service   here            -
backend   customer    service   remote:staging  booking
backend   shop-db     postgres  here            booking, payment
frontend  storefront  service   here            -

lo new <workspace> --profile checkout --up makes and starts them
`,
		"new shop-a --profile checkout --yes": "\nlo up --context shop-a starts them\n",
	} {
		code, out, errOut := run(t, &checkoutCore{}, nil, strings.Fields(args)...)
		if code != 0 || !strings.HasSuffix(out, want) {
			t.Errorf("lo %s: exit %d, %s%s, want %q at the end", args, code, out, errOut, want)
		}
	}
}

// A template can have hundreds of services, so the list says how many a whole template has and not which.
func TestTheProfileOfAWholeTemplate(t *testing.T) {
	t.Parallel()

	c := &checkoutCore{profiles: []contract.Profile{{Name: "checkout", Templates: []contract.ProfileTemplate{{
		Template: "backend", Services: []string{"booking", "customer"}, All: true,
		Remotes: map[string]string{"customer": "staging"},
	}}}}}

	for args, want := range map[string]string{
		"profiles": `PROFILE   TEMPLATE  SERVICES
checkout  backend   all (2)
`,
		"profiles checkout": `TEMPLATE  NAME      KIND     WHERE           NEEDED BY
backend   booking   service  here            -
backend   customer  service  remote:staging  -

lo new <workspace> --profile checkout --up makes and starts them
`,
	} {
		if code, out, errOut := run(t, c, nil, strings.Fields(args)...); code != 0 || out != want {
			t.Errorf("lo %s: exit %d, %s%s, want %q", args, code, out, errOut, want)
		}
	}
}

func TestNewWithoutATemplateTellsWhereTheyAre(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"new", "shop-a"}, {"new", "--dry-run"}} {
		code, _, errOut := run(t, &checkoutCore{}, nil, args...)
		if code != 2 || !strings.Contains(errOut, "lo template ls") || !strings.Contains(errOut, "lo profiles") {
			t.Errorf("%v: exit %d, %s", args, code, errOut)
		}
	}
}

func TestTheShellCompletesProfilesAndContexts(t *testing.T) {
	t.Parallel()

	for args, want := range map[string]string{
		"new shop-a":           "--profile\n--template\n",
		"profiles":             "checkout\nreturns\n",
		"new shop-a --profile": "checkout\nreturns\n",
		"up --context":         "shop-a\n",
		"down --context":       "shop-a\n",
	} {
		code, out, errOut := run(
			t,
			&checkoutCore{},
			nil,
			append([]string{"__completeNoDesc"}, append(strings.Fields(args), "")...)...)
		if names, _, _ := strings.Cut(out, ":"); code != 0 || names != want {
			t.Errorf("lo %s: exit %d, completes %q (%s), want %q", args, code, names, errOut, want)
		}
	}
}
