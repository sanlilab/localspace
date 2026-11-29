package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sanlilab/localspace/internal/config"
)

// lo ui serve runs for days: proxy settings edited in config.yaml since it started must show in the dashboard, and a
// file saved halfway through an edit must keep the last settings that loaded.
func TestProxySettingsFollowTheConfigFile(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "config.yaml")
	write := func(content string) {
		t.Helper()

		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write("proxy:\n  domain: one\n")

	settings, err := config.LoadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	c := New(settings, t.TempDir(), nil, nil)
	c.watchConfig(file)

	for _, step := range []struct{ content, want string }{
		{"proxy:\n  domain: second\n", "second"},
		{"proxy: [\n", "second"},
		{"proxy:\n  domain: third\n  https: false\n", "third"},
	} {
		write(step.content)

		if got := c.proxySettings().Domain; got != step.want {
			t.Errorf("after writing %q: domain %q, want %q", step.content, got, step.want)
		}
	}
}
