package core_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	loCA   = "-----BEGIN CERTIFICATE-----\nlo's CA\n-----END CERTIFICATE-----\n"
	corpCA = "-----BEGIN CERTIFICATE-----\nthe corporate CA\n-----END CERTIFICATE-----\n"
)

// Node reads one file from NODE_EXTRA_CA_CERTS. On a network that re-signs TLS, the user's shell points it at the
// network's root CA; a process service inherits that environment, so setting the variable to lo's CA alone took the
// user's CA away and every call to a remote HTTPS host failed with SELF_SIGNED_CERT_IN_CHAIN. A process service
// gets one file with both; a template's own value still wins, and with nothing to keep, lo's CA alone is the value.
func TestNodeKeepsTheCAsOfTheUsersEnvironment(t *testing.T) {
	root := t.TempDir()
	repo := newRepo(t, root, "web")
	corp := filepath.Join(root, "corp-ca.pem")
	write(t, corp, corpCA)

	loFile := func(home string) string { return filepath.Join(home, "ca", "root.crt") }
	is := func(want func(home string) string) func(*testing.T, string, string) {
		return func(t *testing.T, got, home string) {
			t.Helper()

			if got != want(home) {
				t.Fatalf("NODE_EXTRA_CA_CERTS = %q, want %q", got, want(home))
			}
		}
	}

	for _, tc := range []struct {
		name, host, own string
		check           func(t *testing.T, got, home string)
	}{
		{name: "nothing in the environment", check: is(loFile)},
		{name: "a CA in the environment", host: corp, check: holdsBoth},
		{name: "a file that is not there", host: filepath.Join(root, "gone.pem"), check: is(loFile)},
		{
			name: "the template's own value", host: corp, own: "/etc/team-ca.pem",
			check: is(func(string) string { return "/etc/team-ca.pem" }),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NODE_EXTRA_CA_CERTS", tc.host)

			env := ""
			if tc.own != "" {
				env = fmt.Sprintf("env: {NODE_EXTRA_CA_CERTS: %s}", tc.own)
			}

			i := do.New()
			do.ProvideNamedValue[contract.Engine](i, "engine.native", &fleetEngine{running: map[string]bool{}})
			c, home := newCoreAt(t, i, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {web: %s}
services:
  web: {repo: web, run: process, command: "true", %s}
`, repo, env))
			write(t, loFile(home), loCA)
			mustNew(t, c, "shop-a", "shop", nil)

			tc.check(t, envOf(t, c, "shop-a", "NODE_EXTRA_CA_CERTS"), home)
		})
	}
}

// holdsBoth checks that the file NODE_EXTRA_CA_CERTS names holds the user's CA and lo's.
func holdsBoth(t *testing.T, got, _ string) {
	t.Helper()

	bundle, err := os.ReadFile(got)
	if err != nil {
		t.Fatalf("NODE_EXTRA_CA_CERTS = %q: %v", got, err)
	}

	if text := string(bundle); !strings.Contains(text, corpCA) || !strings.Contains(text, loCA) {
		t.Fatalf("NODE_EXTRA_CA_CERTS = %q holds %q, want both CAs", got, text)
	}
}
