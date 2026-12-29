package core

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/template"
)

// approveDomains checks the domains of templates, by name, against those this machine answers. The domains the machine
// does not answer yet are added, each with its template recorded, when allow is set; otherwise nothing is added and the
// refusal is a [contract.DomainsError] about all of them, for the person who owns the machine to answer.
func (c *Core) approveDomains(templates map[string]template.Template, allow bool) error {
	dns := c.dnsSettings()
	dns.Domains = slices.Clone(dns.Domains)

	var ask contract.DomainsError

	var askers []string

	for _, name := range slices.Sorted(maps.Keys(templates)) {
		missing := c.missingDomains(templates[name], dns)
		if len(missing) == 0 {
			continue
		}

		askers = append(askers, name)
		ask.Domains = append(ask.Domains, missing...)

		for _, d := range missing {
			dns.Domains = append(dns.Domains, config.DNSDomain{Name: d, Template: name})
		}
	}

	switch {
	case len(askers) == 0:
		return nil
	case !allow:
		ask.Template = strings.Join(askers, " and ")

		return contract.Errorf(contract.Conflict, "%w", &ask)
	}

	return c.saveDNS(dns)
}

// missingDomains are the domains of t that a machine with the domains of dns does not answer.
func (c *Core) missingDomains(t template.Template, dns config.DNSSettings) []string {
	set := c.proxySettings()

	var missing []string

	for _, d := range t.Domains {
		covered := config.Covers(dns.Names(), d) || (set.NeedsDNS() && config.Under(d, set.Domain))
		if !covered && !slices.Contains(missing, d) {
			missing = append(missing, d)
		}
	}

	return missing
}

// saveDNS validates and saves the domains the DNS server answers, and uses them from now on.
func (c *Core) saveDNS(next config.DNSSettings) error {
	if err := next.Validate(c.proxySettings()); err != nil {
		return err
	}

	return c.settings.SaveDNS(next)
}

// AddDNSDomain implements [contract.Core].
func (c *Core) AddDNSDomain(ctx context.Context, name string) (contract.Settings, error) {
	dns := c.dnsSettings()

	if !slices.Contains(dns.Names(), name) {
		dns.Domains = append(dns.Domains, config.DNSDomain{Name: name})

		if err := c.saveDNS(dns); err != nil {
			return contract.Settings{}, err
		}
	}

	return c.applyDomains(ctx)
}

// RemoveDNSDomain implements [contract.Core].
func (c *Core) RemoveDNSDomain(ctx context.Context, name string) (contract.Settings, error) {
	dns := c.dnsSettings()

	i := slices.Index(dns.Names(), name)
	if i < 0 {
		return contract.Settings{}, contract.Errorf(contract.NotFound, "the DNS server does not answer %s", name)
	}

	dns.Domains = slices.Delete(dns.Domains, i, i+1)

	if err := c.saveDNS(dns); err != nil {
		return contract.Settings{}, err
	}

	return c.applyDomains(ctx)
}

// applyDomains brings the DNS server in step with the domains just saved, and returns the settings.
func (c *Core) applyDomains(ctx context.Context) (contract.Settings, error) {
	if err := c.apply(ctx, applyOpts{startDNS: true}); err != nil {
		return contract.Settings{}, contract.Errorf(contract.Unavailable,
			"settings saved, but applying them failed: %w", err)
	}

	return c.Settings(ctx)
}

// checkHostsFree refuses a start of services of l when another workspace runs a service with the same host name: a
// name is one workspace's at a time, as a checkout's ports are.
func (c *Core) checkHostsFree(ctx context.Context, l *loaded, services []string) error {
	set := c.proxySettings()
	want := map[string]string{} // host → service

	for _, name := range services {
		if l.t.Services[name].Host != "" {
			want[hostOf(set, l, name)] = name
		}
	}

	if len(want) == 0 {
		return nil
	}

	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return fmt.Errorf("read workspaces: %w", err)
	}

	for _, row := range rows {
		if row.ID == l.row.ID {
			continue
		}

		other, loadErr := c.load(ctx, row)
		if loadErr != nil {
			continue
		}

		for name, s := range other.t.Services {
			host := hostOf(set, other, name)
			svc, taken := want[host]

			if !taken || !s.Expose || !unitRuns(unitOfService(other, name).Status) {
				continue
			}

			return contract.Errorf(
				contract.Conflict,
				"workspace %s runs %s at %s, the name of %s here; lo down %s first, or give the service a host with {workspace}",
				row.Name,
				name,
				host,
				svc,
				row.Name,
			)
		}
	}

	return nil
}

// unitRuns reports whether a unit with status runs or is about to.
func unitRuns(status string) bool {
	return status == contract.UnitRunning || status == contract.UnitStarting
}
