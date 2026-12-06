package core

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// The Corefile decides what the machine's resolver answers: a listed name is this machine, every other name under
// the domain goes on to the network's resolvers, and the proxy's domain keeps answering every name. A zone that
// answered everything would hide the real acme.com.
func TestCorefileAnswersOnlyListedNamesInAZone(t *testing.T) {
	t.Parallel()

	got := corefile(dnsConfig{
		port: 7053, domain: "lo",
		zones:     zonesFor([]string{"acme.com"}, []string{"front.shop-b.acme.com", "front.shop-a.acme.com"}),
		upstreams: []string{"192.168.1.1", "8.8.8.8"},
	})

	want := `lo:7053 {
    template IN A {
        answer "{{ .Name }} 60 IN A 127.0.0.1"
    }
    template IN AAAA {
        rcode NOERROR
    }
    errors
    reload 2s 1s
}
acme.com:7053 {
    hosts {
        ttl 60
        no_reverse
        127.0.0.1 front.shop-a.acme.com
        127.0.0.1 front.shop-b.acme.com
        fallthrough
    }
    forward . 192.168.1.1 8.8.8.8
    errors
}
`
	if got != want {
		t.Errorf("Corefile:\n%s\nwant:\n%s", got, want)
	}
}

// With the proxy's domain on localhost only the zones run, and the first of them reloads the file; without a
// resolver the host names, the container's own resolver is the upstream, and a zone with no names forwards all.
func TestCorefileWithOnlyZonesReloadsAndFallsBackToTheContainersResolver(t *testing.T) {
	t.Parallel()

	got := corefile(dnsConfig{port: 7053, zones: zonesFor([]string{"acme.com", "foo.bar.com"}, nil)})

	want := `acme.com:7053 {
    forward . /etc/resolv.conf
    errors
    reload 2s 1s
}
foo.bar.com:7053 {
    forward . /etc/resolv.conf
    errors
}
`
	if got != want {
		t.Errorf("Corefile:\n%s\nwant:\n%s", got, want)
	}
}

// A name goes to the longest domain that holds it, or the shorter zone would answer it first.
func TestAHostGoesToTheLongestDomainOfTheList(t *testing.T) {
	t.Parallel()

	zones := zonesFor([]string{"acme.com", "dev.acme.com"},
		[]string{"a.dev.acme.com", "b.acme.com", "a.dev.acme.com", "c.other.com"})

	if len(zones) != 2 || !slices.Equal(zones[0].names, []string{"b.acme.com"}) ||
		!slices.Equal(zones[1].names, []string{"a.dev.acme.com"}) {
		t.Fatalf("zones %+v", zones)
	}
}

// A zone forwards to the network's resolvers read from the host. The host's own resolver sends the zone back to the
// DNS server, so what it lists on loopback must not be an upstream, and a container cannot use a link-local address.
func TestUpstreamsAreTheNetworksNotTheHosts(t *testing.T) {
	t.Parallel()

	got := parseNameservers(`# generated
nameserver 127.0.0.1
nameserver ::1
nameserver 192.168.1.1
nameserver fe80::1%en0
nameserver fe80::2
nameserver 192.168.1.1
nameserver 2606:4700:4700::1111
search home
`)
	if want := []string{"192.168.1.1", "2606:4700:4700::1111"}; !slices.Equal(got, want) {
		t.Errorf("upstreams %v, want %v", got, want)
	}

	if only := parseNameservers("nameserver 127.0.0.53\n"); len(only) != 0 {
		t.Errorf("only loopback left %v, want none", only)
	}
}

// A service's own host is the name its URL carries, and a service without one keeps the machine's pattern, so one
// workspace can mix both.
func TestAServiceHostNamesItsPublicURLAndTheRestKeepThePattern(t *testing.T) {
	t.Parallel()

	i := do.New()
	do.ProvideNamedValue[contract.Proxy](i, "proxy.caddy", urlProxy{})

	store, err := state.Open(t.Context(), t.TempDir()+"/localspace.db")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Shutdown(context.WithoutCancel(t.Context())) })

	settings := config.Fixed(config.Settings{Proxy: config.ProxySettings{HTTPS: true, HTTPSPort: 7443}})
	c := New(settings, t.TempDir(), store, i)
	l := &loaded{
		row: db.Workspace{Slug: "shop-a"},
		t: template.Template{Services: map[string]template.Service{
			"front": {Expose: true, Host: "front.{workspace}.acme.com"},
			"api":   {Expose: true},
		}},
	}

	for name, want := range map[string]string{
		"front": "https://front.shop-a.acme.com:7443",
		"api":   "https://api.shop-a.lo:7443",
	} {
		if got := c.publicURL(t.Context(), l, name); got != want {
			t.Errorf("%s: public URL %q, want %q", name, got, want)
		}
	}
}

// urlProxy is the proxy where a test needs only the URL it makes.
type urlProxy struct{ contract.Proxy }

func (urlProxy) URL(host string, tls bool, ports contract.ProxyPorts) string {
	if tls {
		return "https://" + host + ":" + strconv.Itoa(ports.HTTPS)
	}

	return "http://" + host + ":" + strconv.Itoa(ports.HTTP)
}

// `lo proxy dns setup` writes every missing resolver file with one sudo, so the command is one line that holds each
// file; on Linux systemd-resolved restarts once, after the last file.
func TestSetupWritesEveryResolverFileInOneCommand(t *testing.T) {
	t.Parallel()

	mac := resolverSetup("darwin", []string{"lo", "acme.com"}, 7053)
	for _, want := range []string{"/etc/resolver/lo", "/etc/resolver/acme.com"} {
		if !strings.Contains(mac, want) {
			t.Errorf("macOS command lacks %s: %s", want, mac)
		}
	}

	if strings.Count(mac, "mkdir") != 1 || strings.Contains(mac, "\n") {
		t.Errorf("macOS command is not one line with one mkdir: %q", mac)
	}

	linux := resolverSetup("linux", []string{"lo", "acme.com"}, 7053)
	if strings.Count(linux, "systemctl restart") != 1 ||
		!strings.HasSuffix(linux, "sudo systemctl restart systemd-resolved") ||
		!strings.Contains(linux, "Domains=~acme.com") {
		t.Errorf("Linux command: %s", linux)
	}
}
