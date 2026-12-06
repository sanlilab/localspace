package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/config"
)

// legacyHome is a home directory whose configuration still lives in ~/.config/localspace: config.yaml listing that
// templates directory, and one template.
func legacyHome(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LOCALSPACE_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	old := filepath.Join(home, ".config", "localspace")
	if err := os.MkdirAll(filepath.Join(old, "templates", "shop"), 0o750); err != nil {
		t.Fatal(err)
	}

	for name, body := range map[string]string{
		"config.yaml":                    "templates:\n  - ~/.config/localspace/templates\n",
		"templates/shop/localspace.yaml": "services: {}\n",
		"config.yaml.lock":               "",
	} {
		if err := os.WriteFile(filepath.Join(old, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return home
}

// The configuration moves into ~/.localspace with its templates, a template directory config.yaml names follows,
// the old directory goes, and lo finds everything in the new place; a second start moves nothing.
func TestTheConfigurationMovesIntoTheHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")

	home := legacyHome(t)

	if _, moved, err := config.Relocate(); err != nil || !moved {
		t.Fatalf("relocate: moved %v, %v", moved, err)
	}

	settings, err := config.LoadFile(filepath.Join(home, ".localspace", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(home, ".localspace", "templates")
	if !slices.Equal(settings.Templates, []string{want}) {
		t.Fatalf("templates %v, want %s", settings.Templates, want)
	}

	if _, err = os.Stat(filepath.Join(want, "shop", "localspace.yaml")); err != nil {
		t.Fatal(err)
	}

	if _, err = os.Stat(filepath.Join(home, ".config", "localspace")); !os.IsNotExist(err) {
		t.Fatalf("the old directory is still there: %v", err)
	}

	if from, to, ok := config.MovedTemplates(); !ok || !strings.HasSuffix(from, ".config/localspace/templates") ||
		to != want {
		t.Fatalf("moved templates %s -> %s (%v)", from, to, ok)
	}

	if _, again, againErr := config.Relocate(); againErr != nil || again {
		t.Fatalf("second relocate: moved %v, %v", again, againErr)
	}
}

// An entry the home has already is not replaced; it stays in the old directory and the move says so.
func TestTheMoveKeepsWhatTheHomeHasAlready(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")

	home := legacyHome(t)

	if err := os.MkdirAll(filepath.Join(home, ".localspace"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(home, ".localspace", "config.yaml"), []byte("ports: 21000-21999\n"),
		0o600); err != nil {
		t.Fatal(err)
	}

	r, moved, err := config.Relocate()
	if err != nil || !moved || !slices.Equal(r.Kept, []string{"config.yaml"}) {
		t.Fatalf("relocate: moved %v, kept %v, %v", moved, r.Kept, err)
	}

	got, err := os.ReadFile(filepath.Join(home, ".localspace", "config.yaml"))
	if err != nil || string(got) != "ports: 21000-21999\n" {
		t.Fatalf("the home's config.yaml changed: %q, %v", got, err)
	}
}

// With LOCALSPACE_HOME or XDG_CONFIG_HOME set, as in a test or a demo, the user's own configuration stays put.
func TestNoMoveOutsideTheDefaultDirectories(t *testing.T) {
	home := legacyHome(t)
	t.Setenv("LOCALSPACE_HOME", t.TempDir())

	if _, moved, err := config.Relocate(); err != nil || moved {
		t.Fatalf("relocate: moved %v, %v", moved, err)
	}

	if _, err := os.Stat(filepath.Join(home, ".config", "localspace", "config.yaml")); err != nil {
		t.Fatal(err)
	}
}
