package contract

import (
	"context"
	"net"
	"strconv"
)

// Secret is a secret store behind ${secret:path}.
type Secret interface {
	Resolve(ctx context.Context, path string) (string, error)
	Set(ctx context.Context, path, value string) error
	List(ctx context.Context) ([]string, error)
}

// Route sends requests for Host to Upstream.
type Route struct {
	Host     string  `json:"host"`
	Upstream Address `json:"upstream"`
	TLS      bool    `json:"tls"`
}

// ProxyPorts are the host ports a proxy listens on: the configured ones when they are free, else ones localspace
// picked from its port range and keeps.
type ProxyPorts struct {
	HTTP  int `json:"http"`
	HTTPS int `json:"https"`
}

// Default ports of the two schemes, which a URL leaves out.
const (
	defaultHTTPPort  = 80
	defaultHTTPSPort = 443
)

// URL is the address of host through a proxy on ports: https on the HTTPS port when tls, else http on the HTTP
// port, with the port left out when it is the scheme's default, so 443 gives https://host.
func (p ProxyPorts) URL(host string, tls bool) string {
	scheme, port, def := "http", p.HTTP, defaultHTTPPort
	if tls {
		scheme, port, def = "https", p.HTTPS, defaultHTTPSPort
	}

	if port == def {
		return scheme + "://" + host
	}

	return scheme + "://" + net.JoinHostPort(host, strconv.Itoa(port))
}

// ProxyStatus is what a proxy is doing now.
type ProxyStatus struct {
	// State is running, stopped (its container exists but does not run) or missing (it never started or was removed).
	State string `json:"state"`
	// Ports are the ports a running proxy listens on; zero when it does not run.
	Ports ProxyPorts `json:"ports"`
}

// Proxy serves localspace's routes. localspace chooses the ports and tells the proxy; it never assumes
// the configured ones.
type Proxy interface {
	// Apply replaces every localspace route with routes, starting the proxy on ports when it is not running.
	Apply(ctx context.Context, routes []Route, ports ProxyPorts) error
	// URL is the public URL of host, such as http://booking.shop-a.localhost:7080, with the proxy on ports.
	URL(host string, tls bool, ports ProxyPorts) string
	// Upstream is how the proxy reaches a host port that answered on loopback.
	Upstream(loopback string, hostPort int) Address
	// Status reports whether the proxy runs and on which ports.
	Status(ctx context.Context) (ProxyStatus, error)
	// TrustCA exports the proxy's local CA and the command that trusts it; it never runs that command.
	TrustCA(ctx context.Context) (CATrust, error)
}

// ProxyRemover is a [Proxy] that can remove its running instance, so that the next Apply starts a new one (`lo proxy
// restart`). It is optional: a plugin's proxy has no such call.
type ProxyRemover interface {
	Remove(ctx context.Context) error
}

// CATrust is the proxy's local CA certificate and how to trust it.
type CATrust struct {
	Path    string `json:"path"`
	Command string `json:"command"`
}
