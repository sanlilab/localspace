package core_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// shopWithHost is a template whose front end has a name of its own under acme.com.
func shopWithHost(web, host string) string {
	return fmt.Sprintf(`
domains: [acme.com]
defaults: {ref: develop}
repos: {web: %s}
services:
  front:
    repo: web
    run: process
    command: "true"
    port: 3000
    expose: true
    host: %s
`, web, host)
}

// A template comes from a repository, so its domains reach the machine's settings only when the user approves: the
// first New refuses and records nothing, the approved one adds the domain with the template that asked, and a later
// workspace of any template under that domain asks nothing.
func TestTemplateDomainsAreAddedOnlyWithApproval(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)

	web := newRepo(t, t.TempDir(), "web")
	c := newCore(t, withProcessEngine(), "shop", shopWithHost(web, "front.{workspace}.acme.com"))

	_, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shop"})

	refusal, ok := errors.AsType[*contract.DomainsError](err)
	if !ok || refusal.Template != "shop" || !slices.Equal(refusal.Domains, []string{"acme.com"}) {
		t.Fatalf("got %v, want a refusal of acme.com for shop", err)
	}

	if e, isErr := errors.AsType[*contract.Error](err); !isErr || e.Code != contract.Conflict {
		t.Fatalf("got %v, want a conflict", err)
	}

	if got, listErr := c.List(t.Context()); listErr != nil || len(got) != 0 {
		t.Fatalf("a refused New left %v (%v)", got, listErr)
	}

	if saved, loadErr := config.Load(); loadErr != nil || len(saved.DNS.Domains) != 0 {
		t.Fatalf("a refused New saved %+v (%v)", saved.DNS, loadErr)
	}

	if _, err = c.New(
		t.Context(),
		contract.NewRequest{Name: "shop-a", Template: "shop", AllowDomains: true},
	); err != nil {
		t.Fatal(err)
	}

	saved, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}

	if want := []config.DNSDomain{{Name: "acme.com", Template: "shop"}}; !slices.Equal(saved.DNS.Domains, want) {
		t.Fatalf("saved %+v, want %+v", saved.DNS.Domains, want)
	}

	if _, err = c.New(t.Context(), contract.NewRequest{Name: "shop-b", Template: "shop"}); err != nil {
		t.Fatalf("a domain that is approved was asked again: %v", err)
	}
}

// A name without {workspace} is one name for all workspaces, and two of them cannot answer to it: the second start
// is refused, naming the workspace that holds it.
func TestAFixedHostIsRefusedWhileAnotherWorkspaceRunsIt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	web := newRepo(t, t.TempDir(), "web")
	c, home := newCoreAt(t, withProcessEngine(), "shop", shopWithHost(web, "front.acme.com"))

	var first contract.Workspace

	for _, name := range []string{"shop-a", "shop-b"} {
		ws, err := c.New(t.Context(), contract.NewRequest{Name: name, Template: "shop", AllowDomains: true})
		if err != nil {
			t.Fatal(err)
		}

		if first.ID == "" {
			first = ws
		}
	}

	// Another handle on the state writes what a lo running shop-a recorded.
	store, err := state.Open(t.Context(), filepath.Join(home, "localspace.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Shutdown(t.Context()) })

	if err = store.Q().SetUnitStatus(t.Context(), db.SetUnitStatusParams{
		Status: contract.UnitRunning, Owner: first.ID, Name: "front",
	}); err != nil {
		t.Fatal(err)
	}

	_, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-b"})

	var e *contract.Error
	if !errors.As(err, &e) || e.Code != contract.Conflict || !strings.Contains(e.Message, "shop-a") ||
		!strings.Contains(e.Message, "front.acme.com") {
		t.Fatalf("got %v, want a conflict naming shop-a and front.acme.com", err)
	}
}
