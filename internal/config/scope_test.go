package config_test

import (
	"path/filepath"
	"testing"

	"github.com/sanlilab/localspace/internal/config"
)

// Two homes on one machine (a developer's and an integration test's) share Docker's names and labels; their
// machine-wide objects must not share a name, while the default home keeps the names existing installations use.
func TestScopeSeparatesHomes(t *testing.T) {
	user := t.TempDir()
	t.Setenv("HOME", user)

	if got := config.Scope(filepath.Join(user, ".localspace"), "proxy"); got != "proxy" {
		t.Fatalf("default home scoped its names: %q", got)
	}

	a, b := config.Scope(t.TempDir(), "proxy"), config.Scope(t.TempDir(), "proxy")
	if a == "proxy" || b == "proxy" || a == b {
		t.Fatalf("other homes share a name: %q, %q", a, b)
	}
}
