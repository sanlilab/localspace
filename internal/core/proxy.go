package core

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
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

// publicPort is the proxy's port for a template's public URLs.
func (c *Core) publicPort(t template.Template) int {
	if t.HTTPS {
		return c.settings.Proxy.HTTPSPort
	}

	return c.settings.Proxy.HTTPPort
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

	if err = p.Apply(ctx, routes); err != nil {
		return contract.Errorf(contract.Unavailable, "proxy: %w", err)
	}

	return nil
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

	return c.publicURL(l, svc), nil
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
func (c *Core) publicURLs(row db.Workspace) map[string]string {
	t, err := loadTemplate(row.TemplateDir, row.TemplateFile, modeOf(row))
	if err != nil {
		return nil
	}

	l := &loaded{row: row, t: t}
	urls := map[string]string{}

	for name, s := range t.Services {
		if s.Expose {
			urls[name] = c.publicURL(l, name)
		}
	}

	return urls
}
