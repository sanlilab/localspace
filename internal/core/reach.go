package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/env"
	"github.com/sanlilab/localspace/internal/core/state"
)

// containerCAPath is where a container finds the proxy's local CA certificate.
const containerCAPath = "/etc/localspace/ca.crt"

const (
	caWait     = 15 * time.Second
	caInterval = 500 * time.Millisecond
)

// caFile is where the proxy's local CA certificate is exported on the host.
func (c *Core) caFile() string { return filepath.Join(c.home, "ca", "root.crt") }

// caFor is the path of the proxy's CA certificate as a consumer that runs as kind sees it, or "" when the proxy has
// no CA to trust: it has not made one yet, or ip mode uses no proxy.
func (c *Core) caFor(kind contract.RunKind) string {
	if c.proxySettings().Address != config.AddressDomain {
		return ""
	}

	if _, err := os.Stat(c.caFile()); err != nil {
		return ""
	}

	if kind == contract.RunContainer {
		return containerCAPath
	}

	return c.caFile()
}

// nodeCABundle is the file NODE_EXTRA_CA_CERTS names for a process service, or "" for caFile alone. Node reads one
// file from that variable, and a process inherits the user's environment, where a network that re-signs TLS puts
// its root CA; naming caFile alone would take that CA away. The bundle holds the user's file, then caFile, and is
// named by its contents, so a change to either makes a new one. A container does not inherit the variable, and
// the user's path does not exist in it.
func (c *Core) nodeCABundle(kind contract.RunKind, ca string) (string, error) {
	inherited := os.Getenv(env.NodeCAVar)
	if kind != contract.RunProcess || ca == "" || inherited == "" || inherited == ca {
		return "", nil
	}

	theirs, err := os.ReadFile(inherited) //nolint:gosec // G304: the file the user's own environment names.
	if err != nil {
		// A variable naming no file gives Node nothing to keep.
		return "", nil //nolint:nilerr // see above.
	}

	ours, err := os.ReadFile(ca)
	if err != nil {
		return "", fmt.Errorf("read the proxy's CA: %w", err)
	}

	bundle := append(append(theirs, '\n'), ours...)
	sum := sha256.Sum256(bundle)
	path := filepath.Join(filepath.Dir(ca), "node-"+hex.EncodeToString(sum[:8])+".pem")

	// The name is lo's CA directory and the hex of a hash: the user's file decides no part of the path.
	if _, err = os.Stat(path); err == nil { //nolint:gosec // G703: see above.
		return path, nil
	}

	// Written aside and renamed, so a service that starts meanwhile never reads half a bundle.
	tmp, err := os.CreateTemp(filepath.Dir(ca), "node-*.tmp")
	if err != nil {
		return "", fmt.Errorf("write the CAs for Node: %w", err)
	}

	_, err = tmp.Write(bundle)
	err = errors.Join(err, tmp.Close())

	if err == nil {
		err = os.Rename(tmp.Name(), path) //nolint:gosec // G703: see the name above.
	}

	if err != nil {
		_ = os.Remove(tmp.Name())

		return "", fmt.Errorf("write the CAs for Node: %w", err)
	}

	return path, nil
}

// containerHosts are the public hosts a container of l may call: those of l's exposed services, its own and the
// shared instances' it uses. A container cannot resolve them through the system resolver, which the host uses, and
// localhost inside a container is the container, so each is pointed at the host, where the proxy answers (decision
// 0016); under the localhost domain too, whose names would otherwise reach the container itself. Ip mode has no
// names.
func containerHosts(set config.ProxySettings, l *loaded) []string {
	if set.Address != config.AddressDomain {
		return nil
	}

	hosts := map[string]bool{}

	for name, s := range l.t.Services {
		if _, own := l.units[name]; !s.Expose || (l.instance != nil && !own) {
			continue
		}

		hosts[hostOf(set, l, name)] = true
	}

	return slices.Sorted(maps.Keys(hosts))
}

// reachPublic makes u, a container of l, able to call public URLs: the names of the public hosts and the CA that
// signs them.
func (c *Core) reachPublic(u *contract.Unit, l *loaded) {
	u.HostNames = containerHosts(c.proxySettings(), l)

	if c.caFor(contract.RunContainer) != "" {
		u.Mounts = append(
			u.Mounts,
			contract.Mount{Source: c.caFile(), Target: containerCAPath, Bind: true, ReadOnly: true},
		)
	}
}

// ensureCA exports the proxy's local CA before l's services start, so their first run already trusts it. Caddy makes
// the CA when it first serves HTTPS, so the proxy starts here with l's routes, which are announced before their
// services run and answer 502 until then. It does nothing when the CA is exported, l has no HTTPS or there is
// no proxy; a failure leaves the services without the CA, and the proxy's own error is reported by the routes
// applied after the start.
func (c *Core) ensureCA(ctx context.Context, l *loaded) {
	set := c.proxySettings()
	if set.Address != config.AddressDomain || !l.t.TLS(set.HTTPS) || c.caFor(contract.RunProcess) != "" {
		return
	}

	p, err := c.proxy()
	if err != nil {
		return
	}

	planned := routesOf(set, l, p, map[string]bool{}, true)
	if len(planned) == 0 {
		return
	}

	if c.startProxyWith(ctx, p, planned) != nil {
		return
	}

	deadline := time.Now().Add(caWait)

	for {
		_, err = p.TrustCA(ctx)
		if err == nil || time.Now().After(deadline) {
			return
		}

		if e, ok := errors.AsType[*contract.Error](err); !ok || e.Code != contract.Conflict {
			return
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(caInterval):
		}
	}
}

// startProxyWith applies the routes of everything running now plus the planned ones.
func (c *Core) startProxyWith(ctx context.Context, p contract.Proxy, planned []contract.Route) error {
	unlock, err := state.Lock(ctx, c.home, proxyOwner)
	if err != nil {
		return err
	}
	defer unlock()

	routes, err := c.routes(ctx, p)
	if err != nil {
		return err
	}

	have := lo.SliceToMap(routes, func(r contract.Route) (string, bool) { return r.Host, true })
	routes = append(routes, lo.Filter(planned, func(r contract.Route, _ int) bool { return !have[r.Host] })...)

	ports, err := c.reserveProxyPorts(ctx, p, false)
	if err != nil {
		return err
	}

	return p.Apply(ctx, routes, ports)
}
