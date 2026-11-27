package core

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/port"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// proxy returns the proxy the machine settings name.
func (c *Core) proxy() (contract.Proxy, error) {
	name := c.settings.Proxy.Provider
	if name == "" {
		name = "caddy"
	}

	p, err := do.InvokeNamed[contract.Proxy](c.i, "proxy."+name)
	if err != nil {
		return nil, contract.Errorf(contract.Invalid, "no proxy %s; installed: %s",
			name, strings.Join(c.installed("proxy."), ", "))
	}

	return p, nil
}

// host is the proxy host of a workspace's service: <service>.<slug>.localhost.
func host(service, slug string) string {
	return service + "." + slug + ".localhost"
}

// proxyOwner owns the proxy's ports in state.
const proxyOwner = "proxy"

// proxyPorts are the ports the proxy listens on, or will: the ones reserved for it, else the configured ones, which
// are what it gets when they are free. Public URLs are built from them.
func (c *Core) proxyPorts(ctx context.Context) contract.ProxyPorts {
	ports := contract.ProxyPorts{HTTP: c.settings.Proxy.HTTPPort, HTTPS: c.settings.Proxy.HTTPSPort}

	if p, err := c.store.Q().GetPort(ctx, db.GetPortParams{Owner: proxyOwner, Name: "http"}); err == nil {
		ports.HTTP = int(p)
	}

	if p, err := c.store.Q().GetPort(ctx, db.GetPortParams{Owner: proxyOwner, Name: "https"}); err == nil {
		ports.HTTPS = int(p)
	}

	return ports
}

// publicPort is the proxy's port for a template's public URLs.
func (c *Core) publicPort(ctx context.Context, t template.Template) int {
	ports := c.proxyPorts(ctx)
	if t.HTTPS {
		return ports.HTTPS
	}

	return ports.HTTP
}

// reserveProxyPorts settles the proxy's ports: the ports a running proxy listens on; else the recorded
// ones while nothing else took them; else the configured ones when free; else the first free ports of the range.
// What it picks is recorded, so public URLs stay the same from run to run.
func (c *Core) reserveProxyPorts(ctx context.Context, p contract.Proxy) (contract.ProxyPorts, error) {
	status, err := p.Status(ctx)
	if err != nil {
		return contract.ProxyPorts{}, err
	}

	if status.State == contract.UnitRunning {
		return status.Ports, nil
	}

	lo, hi, err := port.ParseRange(c.settings.Ports)
	if err != nil {
		return contract.ProxyPorts{}, err
	}

	reserve := func(name string, prefer int) (int, error) {
		got, reserveErr := port.Reserve(ctx, c.store,
			port.Want{Owner: proxyOwner, Name: name, Prefer: prefer, Recheck: true}, lo, hi)
		if reserveErr != nil {
			return 0, fmt.Errorf("proxy %s port: %w", name, reserveErr)
		}

		return got, nil
	}

	var ports contract.ProxyPorts

	if ports.HTTP, err = reserve("http", c.settings.Proxy.HTTPPort); err != nil {
		return contract.ProxyPorts{}, err
	}

	if ports.HTTPS, err = reserve("https", c.settings.Proxy.HTTPSPort); err != nil {
		return contract.ProxyPorts{}, err
	}

	return ports, nil
}

// reservePublicPorts settles the proxy's ports before a workspace with exposed services starts, so the public URLs
// in its env already carry the port the proxy will listen on.
func (c *Core) reservePublicPorts(ctx context.Context, l *loaded) error {
	exposed := false

	for _, s := range l.t.Services {
		exposed = exposed || s.Expose
	}

	p, err := c.proxy()
	if !exposed || err != nil {
		return nil //nolint:nilerr // without a proxy there are no public URLs to settle
	}

	_, err = c.reserveProxyPorts(ctx, p)

	return err
}

// routes are the proxy routes of every running exposed service; p may be nil to only count them.
func (c *Core) routes(ctx context.Context, p contract.Proxy) ([]contract.Route, error) {
	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("read workspaces: %w", err)
	}

	var routes []contract.Route

	seen := map[string]bool{}

	for _, row := range rows {
		l, loadErr := c.load(ctx, row)
		if loadErr != nil {
			continue // a template that no longer loads has nothing running from this lo
		}

		for _, name := range slices.Sorted(maps.Keys(l.t.Services)) {
			u, ok := l.units[name]
			if part, shared := l.shared[name]; !ok && shared {
				u = part.unit
			}

			h := hostOf(l, name)
			if seen[h] || !l.t.Services[name].Expose || u.Status != contract.UnitRunning || !u.HostPort.Valid {
				continue
			}

			seen[h] = true

			loopback := u.Loopback.String
			if loopback == "" {
				loopback = loopback4
			}

			r := contract.Route{Host: h, TLS: l.t.HTTPS}
			if p != nil {
				r.Upstream = p.Upstream(loopback, int(u.HostPort.Int64))
			}

			routes = append(routes, r)
		}
	}

	return routes, nil
}

// applyRoutes gives the proxy the routes of everything running now; with nothing exposed, no proxy is needed. One
// lo at a time writes the proxy's configuration, so the last writer's routes are complete.
func (c *Core) applyRoutes(ctx context.Context) error {
	p, proxyErr := c.proxy()

	unlock, err := state.Lock(ctx, c.home, "proxy")
	if err != nil {
		return err
	}
	defer unlock()

	routes, err := c.routes(ctx, p)
	if err != nil {
		return err
	}

	if proxyErr != nil {
		if len(routes) == 0 {
			return nil
		}

		return proxyErr
	}

	ports, err := c.portsForApply(ctx, p, len(routes) > 0)
	if err != nil {
		return contract.Errorf(contract.Unavailable, "proxy: %w", err)
	}

	if ports == (contract.ProxyPorts{}) {
		return nil // not running and nothing to serve
	}

	if err = p.Apply(ctx, routes, ports); err != nil {
		return contract.Errorf(contract.Unavailable, "proxy: %w", err)
	}

	return nil
}

// portsForApply are the ports to give the proxy's Apply: reserved ones when there are routes to serve, else those
// of a running proxy, else zero, which means there is nothing to apply.
func (c *Core) portsForApply(ctx context.Context, p contract.Proxy, routes bool) (contract.ProxyPorts, error) {
	if routes {
		return c.reserveProxyPorts(ctx, p)
	}

	status, err := p.Status(ctx)
	if err != nil {
		return contract.ProxyPorts{}, err
	}

	return status.Ports, nil
}

// OpenURL implements [contract.Core]: the public URL of a workspace's service, or of its only exposed service.
func (c *Core) OpenURL(ctx context.Context, name, svc string) (string, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return "", err
	}

	l, err := c.load(ctx, row)
	if err != nil {
		return "", err
	}

	if svc == "" {
		var exposed []string

		for _, s := range slices.Sorted(maps.Keys(l.t.Services)) {
			if l.t.Services[s].Expose {
				exposed = append(exposed, s)
			}
		}

		switch len(exposed) {
		case 0:
			return "", contract.Errorf(contract.NotFound, "workspace %s exposes no service", name)
		case 1:
		default:
			return "", contract.Errorf(contract.Invalid, "name one of the exposed services: %s",
				strings.Join(exposed, ", "))
		}

		svc = exposed[0]
	}

	s, ok := l.t.Services[svc]
	if !ok || !s.Expose {
		return "", contract.Errorf(contract.NotFound, "workspace %s has no exposed service %s", name, svc)
	}

	return c.publicURL(ctx, l, svc), nil
}

// TrustCA implements [contract.Core].
func (c *Core) TrustCA(ctx context.Context) (contract.CATrust, error) {
	p, err := c.proxy()
	if err != nil {
		return contract.CATrust{}, err
	}

	return p.TrustCA(ctx)
}

// publicURLs are the public URLs of a workspace's exposed services, as its template says them now.
func (c *Core) publicURLs(ctx context.Context, row db.Workspace) map[string]string {
	t, err := loadTemplate(row.TemplateDir, row.TemplateFile, modeOf(row))
	if err != nil {
		return nil
	}

	l := &loaded{row: row, t: t}
	urls := map[string]string{}

	for name, s := range t.Services {
		if s.Expose {
			urls[name] = c.publicURL(ctx, l, name)
		}
	}

	return urls
}
