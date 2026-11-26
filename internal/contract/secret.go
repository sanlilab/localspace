package contract

import "context"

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

// Proxy serves localspace's routes.
type Proxy interface {
	// Apply replaces every localspace route with routes, starting the proxy when it is not running.
	Apply(ctx context.Context, routes []Route) error
	// URL is the public URL of host, such as http://booking.shop-a.localhost:7080.
	URL(host string, tls bool) string
	// Upstream is how the proxy reaches a host port that answered on loopback.
	Upstream(loopback string, hostPort int) Address
	// TrustCA exports the proxy's local CA and the command that trusts it; it never runs that command.
	TrustCA(ctx context.Context) (CATrust, error)
}

// CATrust is the proxy's local CA certificate and how to trust it.
type CATrust struct {
	Path    string `json:"path"`
	Command string `json:"command"`
}
