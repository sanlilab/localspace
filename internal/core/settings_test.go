package core_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// The settings page can send anything: a refused value must name its field and leave config.yaml untouched, or the
// next lo would fail to start on a file the dashboard broke.
func TestSetProxyRefusesBadValuesWithoutWriting(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "config.yaml")

	settings, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}

	valid := contract.ProxyConfig{
		Provider: "caddy", HTTPPort: 7080, HTTPSPort: 7443, Address: "domain", Domain: "lo",
		Host: "{service}.{workspace}", IP: "loopback", DNSPort: 7053,
	}

	c := core.New(settings, t.TempDir(), nil, do.New())

	for _, tc := range []struct {
		field  string
		mutate func(*contract.ProxyConfig)
	}{
		{"address", func(p *contract.ProxyConfig) { p.Address = "hostname" }},
		{"ip", func(p *contract.ProxyConfig) { p.IP = "wifi" }},
		{"domain", func(p *contract.ProxyConfig) { p.Domain = "my..lo" }},
		{"domain", func(p *contract.ProxyConfig) { p.Domain = "Lo" }},
		{"host", func(p *contract.ProxyConfig) { p.Host = "{service}-{workspace}" }},
		{"httpPort", func(p *contract.ProxyConfig) { p.HTTPPort = 0 }},
		{"httpsPort", func(p *contract.ProxyConfig) { p.HTTPSPort = 70000 }},
		{"dnsPort", func(p *contract.ProxyConfig) { p.DNSPort = 7080 }},
	} {
		p := valid
		tc.mutate(&p)

		_, setErr := c.SetProxy(t.Context(), p)

		var e *contract.Error
		if !errors.As(setErr, &e) || e.Code != contract.Invalid || !strings.Contains(e.Message, tc.field) {
			t.Errorf("%s: got %v", tc.field, setErr)
		}
	}

	if _, err = os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("config.yaml was written: %v", err)
	}
}

// A lo that runs follows config.yaml for the settings that it once read only when it started, too: a template
// directory added to the file shows in the list with no restart.
func TestARunningLoFollowsATemplateDirectoryAddedToTheFile(t *testing.T) {
	t.Parallel()

	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", processEngine{})

	c, _, file := newCoreOnFile(t, i, "shop", "services: {}\n")
	more := writeTemplate(t, t.TempDir(), "extra", "services: {}\n")

	write(t, file, fmt.Sprintf("templates: [%s, %s]\n", filepath.Join(filepath.Dir(file), "templates"), more))

	list, err := c.Templates(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(list))
	for _, tmpl := range list {
		names = append(names, tmpl.Name)
	}

	slices.Sort(names)

	if !slices.Equal(names, []string{"extra", "shop"}) {
		t.Errorf("templates %v, want extra and shop", names)
	}
}
