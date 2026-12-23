package core_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

// A template edited after `lo new` reaches the workspace at the next start of a stopped service: a service that runs
// keeps its setup, with a warning, until it restarts.
func TestRestartAppliesTheTemplatesNewSetup(t *testing.T) {
	t.Parallel()

	booking := newRepo(t, t.TempDir(), "booking-service")
	marker := filepath.Join(t.TempDir(), "migrated")
	engine := &watchedEngine{onStop: func() {}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	template := func(setup string) string {
		return fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true", setup: %q}
`, booking, setup)
	}

	c, _ := newCoreAt(t, i, "shopping", template("true"))

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	templates, err := c.Templates(t.Context())
	if err != nil || len(templates) != 1 {
		t.Fatalf("templates = %v, %v", templates, err)
	}

	setup := "touch " + marker
	if err = os.WriteFile(
		filepath.Join(templates[0].Dir, "localspace.yaml"),
		[]byte(template(setup)),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	setupOf := func() string {
		ws, getErr := c.Get(t.Context(), "shop-a")
		if getErr != nil {
			t.Fatal(getErr)
		}

		return ws.Services[0].Setup
	}

	var events []string

	up, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{
		"booking runs with other values than its template gives it now: setup; " +
			"lo restart shop-a --service booking applies them",
	}; !slices.Equal(
		up.Warnings, want) ||
		setupOf() != "true" {
		t.Errorf(
			"up of a running service: warnings %q and setup %q, want %q and its old setup",
			up.Warnings,
			setupOf(),
			want,
		)
	}

	restart, err := c.Restart(t.Context(), contract.UpRequest{Name: "shop-a", Progress: func(ev contract.Event) {
		events = append(events, ev.Type+" "+ev.Message)
	}})
	if err != nil {
		t.Fatal(err)
	}

	if _, statErr := os.Stat(marker); statErr != nil || setupOf() != setup || len(restart.Warnings) != 0 {
		t.Errorf("after restart: new setup ran = %t, recorded %q, warnings %q; want it run, recorded %q, no warnings",
			statErr == nil, setupOf(), restart.Warnings, setup)
	}

	if !slices.Contains(events, "unit.starting booking now runs with the command and setup of its template") {
		t.Errorf("restart told %q, want that booking runs with the new setup", events)
	}
}
