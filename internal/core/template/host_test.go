package template_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/core/template"
)

// problemsOf validates a worktree-mode file, which needs no repos, and returns the messages.
func problemsOf(t *testing.T, yaml string) []string {
	t.Helper()

	dir := t.TempDir()
	file := filepath.Join(dir, template.RepoFileName)

	if err := os.WriteFile(file, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}

	_, report, err := template.Load(dir, file, template.WorktreeMode, builtins())
	if err != nil {
		t.Fatal(err)
	}

	var out []string
	for _, p := range report.Problems {
		out = append(out, p.Message)
	}

	return out
}

// A host is a name a person types in a browser and a DNS server answers, so every way it can be wrong must be
// reported before a workspace starts: outside the domains, without expose, twice, or not a name at all.
func TestHostProblemsAreReported(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, yaml, want string
	}{
		{
			"outside the domains",
			"domains: [acme.com]\nservices:\n  front:\n    port: 80\n    expose: true\n    host: front.{workspace}.other.com\n",
			"must be under one of the domains",
		},
		{
			"without domains",
			"services:\n  front:\n    port: 80\n    expose: true\n    host: front.{workspace}.acme.com\n",
			"must be under one of the domains",
		},
		{
			"without expose",
			"domains: [acme.com]\nservices:\n  front:\n    port: 80\n    host: front.{workspace}.acme.com\n",
			"add expose: true",
		},
		{
			"two services one name",
			"domains: [acme.com]\nservices:\n" +
				"  a:\n    port: 80\n    expose: true\n    host: x.{workspace}.acme.com\n" +
				"  b:\n    port: 81\n    expose: true\n    host: x.{workspace}.acme.com\n",
			"have the same host",
		},
		{
			"uppercase",
			"domains: [acme.com]\nservices:\n  front:\n    port: 80\n    expose: true\n    host: Front.{workspace}.acme.com\n",
			"must be lowercase",
		},
		{
			"not a name",
			"domains: [acme.com]\nservices:\n  front:\n    port: 80\n    expose: true\n    host: front_x.{workspace}.acme.com\n",
			"not a valid host name",
		},
		{
			"unknown placeholder",
			"domains: [acme.com]\nservices:\n  front:\n    port: 80\n    expose: true\n    host: '{team}.acme.com'\n",
			"unknown {team}",
		},
		{
			"public suffix",
			"domains: [com]\nservices: {}\n",
			"public suffix",
		},
		{
			"domain not a name",
			"domains: ['acme.com.']\nservices: {}\n",
			"must be DNS labels",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			problems := problemsOf(t, tc.yaml)

			if tc.want == "" {
				if len(problems) != 0 {
					t.Fatalf("problems: %v", problems)
				}

				return
			}

			if len(problems) != 1 || !strings.Contains(problems[0], tc.want) {
				t.Fatalf("problems %q, want one with %q", problems, tc.want)
			}
		})
	}
}

// Both fields are part of a repository's .localspace.yaml, and an image service that is exposed takes a host as well.
func TestHostOfAnImageServiceUnderADomainIsValid(t *testing.T) {
	t.Parallel()

	yaml := "domains: [acme.com]\nservices:\n  mail:\n    image: mailhog/mailhog\n    port: 8025\n    expose: true\n    host: mail.{workspace}.acme.com\n"

	if problems := problemsOf(t, yaml); len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
}

// {workspace} and {service} are the only replacements, and a host without {workspace} is one name for every
// workspace, which only one of them holds.
func TestHostForReplacesPlaceholders(t *testing.T) {
	t.Parallel()

	s := template.Service{Host: "{service}.{workspace}.acme.com"}
	if got := s.HostFor("front", "shop-a"); got != "front.shop-a.acme.com" {
		t.Fatalf("HostFor = %q", got)
	}

	if s.HasFixedHost() {
		t.Fatal("a host with {workspace} is per workspace")
	}

	if fixed := (template.Service{Host: "front.acme.com"}); !fixed.HasFixedHost() ||
		fixed.HostFor("x", "y") != "front.acme.com" {
		t.Fatal("front.acme.com is one name for all workspaces")
	}
}

// An alias is a fixed name that DNS must answer and one workspace holds: it must be a plain name under a domain, on an
// exposed service, and no other name of the template.
func TestAliasProblemsAreReported(t *testing.T) {
	t.Parallel()

	const head = "domains: [acme.com]\nservices:\n"

	for _, tc := range []struct {
		name, yaml, want string
	}{
		{"valid", head + "  web:\n    port: 80\n    expose: true\n    aliases: [sso.acme.com]\n", ""},
		{"without expose", head + "  web:\n    port: 80\n    aliases: [sso.acme.com]\n", "add expose: true"},
		{
			"outside the domains",
			head + "  web:\n    port: 80\n    expose: true\n    aliases: [sso.other.com]\n",
			"must be under one of the domains",
		},
		{
			"placeholder",
			head + "  web:\n    port: 80\n    expose: true\n    aliases: ['{workspace}.acme.com']\n",
			"one fixed name",
		},
		{
			"uppercase", head + "  web:\n    port: 80\n    expose: true\n    aliases: [SSO.acme.com]\n",
			"must be lowercase",
		},
		{
			"not a name", head + "  web:\n    port: 80\n    expose: true\n    aliases: [sso_x.acme.com]\n",
			"not a valid host name",
		},
		{
			"twice", head + "  web:\n    port: 80\n    expose: true\n    aliases: [sso.acme.com, sso.acme.com]\n",
			"listed twice",
		},
		{
			"two services",
			head + "  a:\n    port: 80\n    expose: true\n    aliases: [sso.acme.com]\n" +
				"  b:\n    port: 81\n    expose: true\n    aliases: [sso.acme.com]\n",
			"have the same alias",
		},
		{
			"a host of a service",
			head + "  a:\n    port: 80\n    expose: true\n    aliases: [sso.acme.com]\n" +
				"  b:\n    port: 81\n    expose: true\n    host: sso.acme.com\n",
			"is the host of a service",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			problems := problemsOf(t, tc.yaml)

			if tc.want == "" {
				if len(problems) != 0 {
					t.Fatalf("problems: %v", problems)
				}

				return
			}

			if len(problems) != 1 || !strings.Contains(problems[0], tc.want) {
				t.Fatalf("problems %q, want one with %q", problems, tc.want)
			}
		})
	}
}
