package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sanlilab/localspace/internal/config"
)

// The settings page rewrites only the proxy section: the rest of config.yaml, comments included, is the user's.
func TestSaveProxyKeepsTheRestOfTheFile(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "config.yaml")

	before := "# my machine\nengines:\n  container: docker # keep\nproxy:\n  http_port: 9000\nports: 21000-21999\n"
	if err := os.WriteFile(file, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}

	want := config.ProxySettings{Domain: "test", HTTPS: true}.WithDefaults()
	if err := open(t, file).SaveProxy(want); err != nil {
		t.Fatal(err)
	}

	got, err := config.LoadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	if got.Proxy != want || got.Ports != "21000-21999" || got.Engines.Container != "docker" {
		t.Fatalf("loaded %+v", got)
	}

	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(text), "# my machine") || !strings.Contains(string(text), "# keep") {
		t.Fatalf("comments lost:\n%s", text)
	}
}

// Saving one section must not undo another saved meanwhile: a proxy save that read mcp.enabled before the MCP
// switch turned it on would otherwise write the old value back, and the switch would silently not hold. Each save
// is by a lo of its own, as the dashboard's and the command line's are.
func TestConcurrentSavesKeepEachOthersSections(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "config.yaml")
	proxy := config.ProxySettings{Domain: "test", HTTPS: true}.WithDefaults()

	var wg sync.WaitGroup

	for range 20 {
		one, other := open(t, file), open(t, file)

		wg.Go(func() {
			if err := one.SaveProxy(proxy); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if err := other.SaveMCP(config.MCPSettings{Enabled: true}); err != nil {
				t.Error(err)
			}
		})
	}

	wg.Wait()

	got, err := config.LoadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	if !got.MCP.Enabled || got.Proxy != proxy {
		t.Fatalf("after concurrent saves: mcp %+v, proxy %+v", got.MCP, got.Proxy)
	}
}

// HTTPS is the default only when config.yaml does not mention it: a file that says https: false keeps HTTP.
func TestHTTPSDefaultsOnUnlessTheFileSaysOff(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "config.yaml")

	if s, err := config.LoadFile(file); err != nil || !s.Proxy.HTTPS {
		t.Fatalf("no config.yaml: https=%v err=%v, want true", s.Proxy.HTTPS, err)
	}

	if err := os.WriteFile(file, []byte("proxy:\n  https: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if s, err := config.LoadFile(file); err != nil || s.Proxy.HTTPS {
		t.Fatalf("https: false: https=%v err=%v, want false", s.Proxy.HTTPS, err)
	}
}
