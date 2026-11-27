package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

func proxyConfig(s config.ProxySettings) contract.ProxyConfig {
	return contract.ProxyConfig{
		Provider: s.Provider, HTTPPort: s.HTTPPort, HTTPSPort: s.HTTPSPort, Address: s.Address, Domain: s.Domain,
		Host: s.Host, HTTPS: s.HTTPS, IP: s.IP, DNSPort: s.DNSPort,
	}
}

func settingsOf(p contract.ProxyConfig) config.ProxySettings {
	return config.ProxySettings{
		Provider: p.Provider, HTTPPort: p.HTTPPort, HTTPSPort: p.HTTPSPort, Address: p.Address, Domain: p.Domain,
		Host: p.Host, HTTPS: p.HTTPS, IP: p.IP, DNSPort: p.DNSPort,
	}
}

// Settings implements [contract.Core].
func (c *Core) Settings(ctx context.Context) (contract.Settings, error) {
	set := c.proxySettings()

	dns, err := c.DNS(ctx)
	if err != nil {
		return contract.Settings{}, err
	}

	// The CA is shown when there is one; not reaching it (Docker down) leaves the rest of the settings readable.
	ca, _ := c.CA(ctx)

	return contract.Settings{Proxy: proxyConfig(set), DNS: dns, Example: c.example(ctx, set), CA: ca}, nil
}

// SetProxy implements [contract.Core].
func (c *Core) SetProxy(ctx context.Context, in contract.ProxyConfig) (contract.Settings, error) {
	old := c.proxySettings()

	next := settingsOf(in)
	if next.Provider == "" {
		next.Provider = old.Provider
	}

	if err := c.validateProxy(next); err != nil {
		return contract.Settings{}, err
	}

	before, err := c.runningURLs(ctx)
	if err != nil {
		return contract.Settings{}, err
	}

	if err = config.SaveProxy(next); err != nil {
		return contract.Settings{}, err
	}

	c.setProxySettings(next)

	moved := next.HTTPPort != old.HTTPPort || next.HTTPSPort != old.HTTPSPort
	if moved {
		// A recorded fallback port no longer applies once the setting asks for another one.
		if err = c.forgetProxyPorts(ctx, old, next); err != nil {
			return contract.Settings{}, err
		}
	}

	if err = c.apply(ctx, applyOpts{movePorts: moved, startDNS: true}); err != nil {
		return contract.Settings{}, contract.Errorf(
			contract.Unavailable,
			"settings saved, but applying them failed: %w",
			err,
		)
	}

	after, err := c.runningURLs(ctx)
	if err != nil {
		return contract.Settings{}, err
	}

	out, err := c.Settings(ctx)
	if err != nil {
		return contract.Settings{}, err
	}

	out.Restart = restartNeeded(before, after)

	return out, nil
}

// validateProxy checks next the way the settings file is checked, plus what only a running machine can tell: the
// provider is installed and, for ip: lan, the machine has a LAN address.
func (c *Core) validateProxy(next config.ProxySettings) error {
	if err := next.Validate(); err != nil {
		return err
	}

	if !slices.Contains(c.installed("proxy."), next.Provider) {
		return contract.Errorf(contract.Invalid, "provider %q is not installed; installed: %s",
			next.Provider, strings.Join(c.installed("proxy."), ", "))
	}

	if next.Address == config.AddressIP && next.IP == config.IPLAN {
		if _, err := lanIP(); err != nil {
			return err
		}
	}

	return nil
}

// forgetProxyPorts drops the recorded port of each proxy port whose setting changed.
func (c *Core) forgetProxyPorts(ctx context.Context, old, next config.ProxySettings) error {
	for name, changed := range map[string]bool{
		"http": next.HTTPPort != old.HTTPPort, "https": next.HTTPSPort != old.HTTPSPort,
	} {
		if !changed {
			continue
		}

		err := c.store.Q().DeletePort(ctx, db.DeletePortParams{Owner: proxyOwner, Name: name})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("forget the proxy's %s port: %w", name, err)
		}
	}

	return nil
}

// runningURLs are the public URLs of the exposed services of every workspace that has a running unit, by workspace.
func (c *Core) runningURLs(ctx context.Context) (map[string]map[string]string, error) {
	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("read workspaces: %w", err)
	}

	out := map[string]map[string]string{}

	for _, row := range rows {
		l, loadErr := c.load(ctx, row)
		if loadErr != nil {
			continue
		}

		running := false

		for _, u := range l.units {
			running = running || u.Status == contract.UnitRunning
		}

		if running {
			out[row.Name] = c.publicURLs(ctx, l)
		}
	}

	return out, nil
}

// restartNeeded are the workspaces whose public URLs differ between before and after: their running services were
// started with the old ones in their env.
func restartNeeded(before, after map[string]map[string]string) []string {
	var names []string

	for name, urls := range before {
		if !maps.Equal(urls, after[name]) {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names
}
