package core

import (
	"context"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/port"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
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

	settings, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}

	c := New(settings, t.TempDir(), nil, do.New())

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

// statusProxy is a proxy that reports one status.
type statusProxy struct {
	contract.Proxy

	status contract.ProxyStatus
}

func (p statusProxy) Status(context.Context) (contract.ProxyStatus, error) { return p.status, nil }

// freePorts are n ports that nothing listens on now, all different.
func freePorts(t *testing.T, n int) []int {
	t.Helper()

	// Below the ephemeral ranges (Linux from 32768, macOS from 49152): a port the kernel picked for a listener and let go
	// can be the source port of another test's outgoing connection before this test reserves it.
	const lo, hi = 12000, 20000

	var ports []int

	for p := lo + rand.IntN(hi-lo-1000); len(ports) < n && p < hi; p++ {
		if port.Free(t.Context(), p) {
			ports = append(ports, p)
		}
	}

	if len(ports) < n {
		t.Fatalf("fewer than %d free ports below %d", n, hi)
	}

	return ports
}

// A user who upgrades from the fallback ports 7080 and 7443 gets the configured ports on the next start of the proxy,
// when they are free now. A proxy that runs keeps its ports: running services carry them in their URLs.
func TestAStoppedProxyLeavesTheFallbackPortsForTheConfiguredOnes(t *testing.T) {
	t.Parallel()

	ports := freePorts(t, 4)
	configured := contract.ProxyPorts{HTTP: ports[0], HTTPS: ports[1]}
	fallback := contract.ProxyPorts{HTTP: ports[2], HTTPS: ports[3]}

	store, err := state.Open(t.Context(), t.TempDir()+"/localspace.db")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Shutdown(context.WithoutCancel(t.Context())) })

	for name, port := range map[string]int{httpName: fallback.HTTP, httpsName: fallback.HTTPS} {
		if err = store.Q().InsertPort(t.Context(),
			db.InsertPortParams{Port: int64(port), Owner: proxyOwner, Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	c := New(config.Fixed(config.Settings{
		Ports: "21000-21999",
		Proxy: config.ProxySettings{HTTPPort: configured.HTTP, HTTPSPort: configured.HTTPS},
	}), t.TempDir(), store, do.New())

	running := statusProxy{status: contract.ProxyStatus{State: contract.UnitRunning, Ports: fallback}}

	got, err := c.reserveProxyPorts(t.Context(), running, false)
	if err != nil || got != fallback {
		t.Fatalf("running proxy: ports %v, error %v, want %v", got, err, fallback)
	}

	got, err = c.reserveProxyPorts(t.Context(), statusProxy{}, false)
	if err != nil || got != configured {
		t.Fatalf("stopped proxy: ports %v, error %v, want %v", got, err, configured)
	}
}
