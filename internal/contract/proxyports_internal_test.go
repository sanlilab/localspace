package contract

import "testing"

// A proxy on the standard ports gives URLs without a port, as browsers write them; any other port stays in the URL.
func TestProxyURLsLeaveOutTheDefaultPort(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		ports ProxyPorts
		tls   bool
		want  string
	}{
		{ProxyPorts{HTTP: 80, HTTPS: 443}, true, "https://web.shop-a.lo"},
		{ProxyPorts{HTTP: 80, HTTPS: 443}, false, "http://web.shop-a.lo"},
		{ProxyPorts{HTTP: 7080, HTTPS: 7443}, true, "https://web.shop-a.lo:7443"},
		{ProxyPorts{HTTP: 7080, HTTPS: 443}, false, "http://web.shop-a.lo:7080"},
	} {
		if got := tc.ports.URL("web.shop-a.lo", tc.tls); got != tc.want {
			t.Errorf("%+v tls=%t: got %s, want %s", tc.ports, tc.tls, got, tc.want)
		}
	}
}
