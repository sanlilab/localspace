package caddy

import (
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// On Linux Caddy shares the host's network, so a listener on every interface would serve the workspaces to the
// whole LAN; elsewhere it runs in a container whose ports the engine publishes on 127.0.0.1 only. Either way only
// this machine reaches the proxy.
func TestTheProxyListensOnlyWhereThisMachineReachesIt(t *testing.T) {
	t.Parallel()

	ports := contract.ProxyPorts{HTTP: 80, HTTPS: 443}

	for goos, want := range map[string][2]string{
		"linux":  {"127.0.0.1:80", "127.0.0.1:443"},
		"darwin": {":80", ":443"},
	} {
		t.Run(goos, func(t *testing.T) {
			t.Parallel()

			routes := []contract.Route{{
				Host: "web.shop.lo", TLS: true, Upstream: contract.Address{Host: "127.0.0.1", Port: 3000},
			}}
			servers := serverConfig(routes, ports, goos)["apps"].(object)["http"].(object)["servers"].(object)

			for i, name := range []string{httpScheme, "https"} {
				got := servers[name].(object)["listen"].([]string)
				if len(got) != 1 || got[0] != want[i] {
					t.Errorf("%s listens on %v, want %s", name, got, want[i])
				}
			}
		})
	}
}
