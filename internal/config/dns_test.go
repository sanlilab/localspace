package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/config"
)

// A domain the DNS server answers takes every name under it, so a public suffix, which would send all of .com to this
// machine's resolver, and anything that is not a lowercase name must be refused.
func TestDNSDomainsAreRefusedWhenTheyAreNotDomains(t *testing.T) {
	t.Parallel()

	for _, d := range []string{"com", "co.uk", "Acme.com", "acme.com.", "", "acme..com", "a_b.com", "-a.com"} {
		if err := config.ValidateDNSDomain(d); err == nil {
			t.Errorf("%q is accepted", d)
		}
	}

	for _, d := range []string{"acme.com", "dev.acme.co.uk", "foo.bar.com", "acme.lo"} {
		if err := config.ValidateDNSDomain(d); err != nil {
			t.Errorf("%q: %v", d, err)
		}
	}
}

// proxy.domain takes several labels, but the longest host name, a 63-character service and workspace label before the
// domain, must still fit in 253 characters.
func TestProxyDomainTakesSeveralLabelsThatFit(t *testing.T) {
	t.Parallel()

	label := strings.Repeat("a", 63)
	fits := label + "." + label // 127 characters: too long once two labels go before it
	short := strings.Repeat("b", 60) + "." + strings.Repeat("c", 60)

	for domain, ok := range map[string]bool{
		"lo": true, "acme.lo": true, short: true, fits: false, "lo.": false, "a..lo": false, "Acme.lo": false,
	} {
		err := config.ProxySettings{Domain: domain}.WithDefaults().Validate()
		if (err == nil) != ok {
			t.Errorf("domain %q: got %v, want accepted %t", domain, err, ok)
		}
	}
}

// A domain a template asked for is recorded with it, and one added by hand is a bare name; saving them must keep the
// rest of config.yaml and read back as written.
func TestSaveDNSKeepsTheRestAndRecordsTheTemplate(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)

	file := filepath.Join(cfg, "localspace", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(file, []byte("# mine\nports: 21000-21999 # keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	want := config.DNSSettings{Domains: []config.DNSDomain{{Name: "acme.com", Template: "shop"}, {Name: "foo.bar.com"}}}
	if err := config.SaveDNS(want); err != nil {
		t.Fatal(err)
	}

	got, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}

	if len(got.DNS.Domains) != 2 || got.DNS.Domains[0] != want.Domains[0] || got.DNS.Domains[1] != want.Domains[1] ||
		got.Ports != "21000-21999" {
		t.Fatalf("loaded %+v", got)
	}

	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	for _, keep := range []string{"# mine", "# keep", "- foo.bar.com", "template: shop"} {
		if !strings.Contains(string(text), keep) {
			t.Fatalf("%q missing:\n%s", keep, text)
		}
	}
}

// config.yaml is edited by hand, so a bad domain in it must stop lo with the setting's name, not be dropped.
func TestLoadRefusesABadDNSDomain(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)

	file := filepath.Join(cfg, "localspace", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}

	for _, body := range []string{"dns:\n  domains: [com]\n", "dns:\n  domains: [acme.com, acme.com]\n", "dns:\n  domains: [lo]\n"} {
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "dns.domains") {
			t.Errorf("%q: got %v", body, err)
		}
	}
}
