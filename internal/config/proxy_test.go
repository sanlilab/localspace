package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/config"
)

// The settings page rewrites only the proxy section: the rest of config.yaml, comments included, is the user's.
func TestSaveProxyKeepsTheRestOfTheFile(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)

	file := filepath.Join(cfg, "localspace", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}

	before := "# my machine\nengines:\n  container: docker # keep\nproxy:\n  http_port: 9000\nports: 21000-21999\n"
	if err := os.WriteFile(file, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}

	want := config.ProxySettings{Domain: "test", HTTPS: true}.WithDefaults()
	if err := config.SaveProxy(want); err != nil {
		t.Fatal(err)
	}

	got, err := config.Load()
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
