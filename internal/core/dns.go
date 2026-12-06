package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/port"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

const (
	dnsUnitName = "dns"
	// dnsImage is CoreDNS, which answers localspace's names with 127.0.0.1.
	dnsImage   = "coredns/coredns:1.12.4"
	dnsDirMode = 0o755 // the container's user must read it; it holds no secrets
	dnsFile    = 0o644
	dnsConf    = "/etc/coredns"
	// dnsSetupCommand is what someone runs, once, to send the domains' names to the DNS server.
	dnsSetupCommand = "lo proxy dns setup"
	// dnsLayout numbers the shape of the DNS container: one that runs without the reload plugin is replaced.
	dnsLayout = 2
	// containerResolv is the upstream a Corefile falls back to: the resolvers the container itself has.
	containerResolv = "/etc/resolv.conf"
)

// dnsRecord is what localspace remembers of the DNS container it started.
type dnsRecord struct {
	Engine   string          `json:"engine"`
	Endpoint string          `json:"endpoint"`
	Handle   contract.Handle `json:"handle"`
	// Layout is [dnsLayout] when the container started.
	Layout int `json:"layout"`
	// Want is the dns_port setting the container was started for; Port is the port it got, which differs from Want
	// when something else held Want.
	Want int `json:"want"`
	Port int `json:"port"`
}

func (c *Core) dnsDir() string { return filepath.Join(c.home, "dns") }

func (c *Core) readDNS() *dnsRecord {
	b, err := os.ReadFile(filepath.Join(c.dnsDir(), "state.json"))
	if err != nil {
		return nil
	}

	var rec dnsRecord
	if json.Unmarshal(b, &rec) != nil {
		return nil
	}

	return &rec
}

func (c *Core) writeDNS(rec dnsRecord) error {
	b, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("encode the DNS record: %w", err)
	}

	if err = os.WriteFile(filepath.Join(c.dnsDir(), "state.json"), b, dnsFile); err != nil {
		return fmt.Errorf("record the DNS container: %w", err)
	}

	return nil
}

// dnsZone is a domain that the DNS server answers only the names of workspaces under.
type dnsZone struct {
	domain string
	names  []string
}

// dnsConfig is what a Corefile says: the port, the proxy's domain when its every name is answered, the zones that
// answer only the names listed, and where every other name goes.
type dnsConfig struct {
	port   int
	domain string
	zones  []dnsZone
	// upstreams are the resolvers the zones forward the other names to; none means the container's own.
	upstreams []string
}

// corefile is CoreDNS's configuration. Every name under the proxy's domain is 127.0.0.1, with an empty answer for
// IPv6 so resolvers that ask for AAAA first do not wait; every other name there is refused. A zone answers the names
// listed with 127.0.0.1 and forwards the rest to the upstreams, so the real names under it keep working. The reload
// plugin applies a rewritten file without a restart.
func corefile(cfg dnsConfig) string {
	var b strings.Builder

	reload := "    reload 2s 1s\n"

	if cfg.domain != "" {
		fmt.Fprintf(&b, `%s:%d {
    template IN A {
        answer "{{ .Name }} 60 IN A 127.0.0.1"
    }
    template IN AAAA {
        rcode NOERROR
    }
    errors
%s}
`, cfg.domain, cfg.port, reload)

		reload = ""
	}

	forward := containerResolv
	if len(cfg.upstreams) > 0 {
		forward = strings.Join(cfg.upstreams, " ")
	}

	for _, z := range cfg.zones {
		fmt.Fprintf(&b, "%s:%d {\n", z.domain, cfg.port)

		if len(z.names) > 0 {
			b.WriteString("    hosts {\n        ttl 60\n        no_reverse\n")

			for _, n := range z.names {
				fmt.Fprintf(&b, "        127.0.0.1 %s\n", n)
			}

			b.WriteString("        fallthrough\n    }\n")
		}

		fmt.Fprintf(&b, "    forward . %s\n    errors\n%s}\n", forward, reload)

		reload = ""
	}

	return b.String()
}

// zonesFor are the zones of domains, each with the hosts that fall under it and under no longer domain of the list,
// sorted.
func zonesFor(domains, hosts []string) []dnsZone {
	byDomain := map[string][]string{}

	for _, h := range hosts {
		var owner string

		for _, d := range domains {
			if config.Under(h, d) && len(d) > len(owner) {
				owner = d
			}
		}

		if owner != "" && !slices.Contains(byDomain[owner], h) {
			byDomain[owner] = append(byDomain[owner], h)
		}
	}

	zones := lo.Map(slices.Sorted(slices.Values(domains)), func(d string, _ int) dnsZone {
		slices.Sort(byDomain[d])

		return dnsZone{domain: d, names: byDomain[d]}
	})

	return slices.CompactFunc(zones, func(a, b dnsZone) bool { return a.domain == b.domain })
}

// parseNameservers are the nameserver addresses of a resolv.conf that a container can reach: not loopback, which is
// the container itself, nor unspecified, nor link-local or with a zone.
func parseNameservers(content string) []string {
	var out []string

	for line := range strings.SplitSeq(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}

		addr, err := netip.ParseAddr(fields[1])
		if err != nil || addr.Zone() != "" || addr.IsLoopback() || addr.IsUnspecified() || addr.IsLinkLocalUnicast() {
			continue
		}

		if s := addr.String(); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}

	return out
}

// hostUpstreams are the resolvers this machine asks for names outside localspace's domains. The system's own
// resolver sends a zone's domain back to the DNS server, so a zone cannot forward to it: these are read from the
// files that name the network's resolvers.
func hostUpstreams(goos string) []string {
	files := []string{"/etc/resolv.conf"}
	if goos == goosLinux {
		files = []string{"/run/systemd/resolve/resolv.conf", "/etc/resolv.conf"}
	}

	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}

		if ns := parseNameservers(string(b)); len(ns) > 0 {
			return ns
		}
	}

	return nil
}

// workspaceHosts are the host names the exposed services of every workspace that has a host of its own use, and
// their aliases, which DNS answers whichever workspace holds them.
func (c *Core) workspaceHosts(ctx context.Context) ([]string, error) {
	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("read workspaces: %w", err)
	}

	set := c.proxySettings()

	var hosts []string

	for _, row := range rows {
		l, loadErr := c.load(ctx, row)
		if loadErr != nil {
			continue // a template that no longer loads names nothing
		}

		for name, s := range l.t.Services {
			if s.Expose && s.Host != "" {
				hosts = append(hosts, hostOf(set, l, name))
			}

			if s.Expose {
				hosts = append(hosts, s.Aliases...)
			}
		}
	}

	return hosts, nil
}

// writeCorefile writes the Corefile for the settings and the workspaces as they are now, for the DNS server on port p.
// The file is replaced whole, so a server that reloads it never reads half of one.
func (c *Core) writeCorefile(ctx context.Context, p int) error {
	// One lo at a time writes it, as with the proxy's configuration, so the last writer's names are complete.
	unlock, err := state.Lock(ctx, c.home, proxyOwner)
	if err != nil {
		return err
	}
	defer unlock()

	set, dns := c.proxySettings(), c.dnsSettings()
	cfg := dnsConfig{port: p, upstreams: hostUpstreams(runtime.GOOS)}

	if set.NeedsDNS() {
		cfg.domain = set.Domain
	}

	if len(dns.Domains) > 0 {
		var hosts []string

		if hosts, err = c.workspaceHosts(ctx); err != nil {
			return err
		}

		cfg.zones = zonesFor(dns.Names(), hosts)
	}

	if err = os.MkdirAll(c.dnsDir(), dnsDirMode); err != nil {
		return fmt.Errorf("create %s: %w", c.dnsDir(), err)
	}

	file := filepath.Join(c.dnsDir(), "Corefile")
	text := []byte(corefile(cfg))

	if old, readErr := os.ReadFile(file); readErr == nil && string(old) == string(text) {
		return nil
	}

	tmp := file + ".new"
	if err = os.WriteFile(tmp, text, dnsFile); err != nil {
		return fmt.Errorf("write the Corefile: %w", err)
	}

	if err = os.Rename(tmp, file); err != nil {
		return fmt.Errorf("write the Corefile: %w", err)
	}

	return nil
}

// refreshDNSNames rewrites the Corefile of a DNS server that was started, for the names workspaces use now. It
// touches no container: the server reloads the file, and one that is not running reads it when it starts.
func (c *Core) refreshDNSNames(ctx context.Context) error {
	rec := c.readDNS()
	if rec == nil || !c.dnsSettings().NeedsServer(c.proxySettings()) {
		return nil
	}

	return c.writeCorefile(ctx, rec.Port)
}

// dnsUnit is the DNS container: published on 127.0.0.1 only, in the proxy's Docker scope.
func (c *Core) dnsUnit(endpoint string, p int) contract.Unit {
	return contract.Unit{
		Owner: c.scoped(proxyOwner), Name: dnsUnitName, Endpoint: endpoint, Image: dnsImage,
		Args:       []string{"-conf", dnsConf + "/Corefile"},
		Mounts:     []contract.Mount{{Source: c.dnsDir(), Target: dnsConf, Bind: true, ReadOnly: true}},
		Publish:    []int{p},
		PublishUDP: []int{p},
	}
}

// dnsPort is the port the DNS server listens on, or will: the one reserved for it, else the configured one.
func (c *Core) dnsPort(ctx context.Context) int {
	if p, err := c.store.Q().GetPort(ctx, db.GetPortParams{Owner: proxyOwner, Name: dnsUnitName}); err == nil {
		return int(p)
	}

	return c.proxySettings().DNSPort
}

// reconcileDNS brings the DNS container in step with the settings: gone when no domain needs it, and, when start is
// set or it runs already, running on the current port with the names of the workspaces as they are now. Without
// start a stopped or missing container stays so, as the proxy does with no routes.
func (c *Core) reconcileDNS(ctx context.Context, start bool) error {
	set := c.proxySettings()
	rec := c.readDNS()

	if !c.dnsSettings().NeedsServer(set) {
		return c.removeDNS(ctx, rec)
	}

	if rec == nil {
		if !start {
			return nil
		}

		return c.startDNS(ctx, set, nil)
	}

	running, err := c.dnsRunning(ctx, rec)
	if err != nil {
		return err
	}

	if running && rec.Layout == dnsLayout && rec.Want == set.DNSPort {
		// The server reloads its Corefile, so new domains and names need no restart.
		return c.writeCorefile(ctx, rec.Port)
	}

	if running {
		// Started in an older shape or for another port: replace it. Its own port looks busy until it is gone.
		if err = c.removeDNS(ctx, rec); err != nil {
			return err
		}
	}

	if !start && !running {
		return nil
	}

	return c.startDNS(ctx, set, rec)
}

// dnsRunning reports whether the container of rec runs.
func (c *Core) dnsRunning(ctx context.Context, rec *dnsRecord) (bool, error) {
	engine, err := c.engine(rec.Engine)
	if err != nil {
		return false, err
	}

	state, err := engine.Status(ctx, c.dnsUnit(rec.Endpoint, rec.Port), rec.Handle)
	if err != nil {
		return false, err
	}

	return state == contract.UnitRunning, nil
}

func (c *Core) startDNS(ctx context.Context, set config.ProxySettings, old *dnsRecord) error {
	if old != nil && old.Want != set.DNSPort {
		// The setting moved the port: the recorded fallback no longer applies.
		if err := c.store.Q().DeletePort(ctx, db.DeletePortParams{Owner: proxyOwner, Name: dnsUnitName}); err != nil {
			return fmt.Errorf("forget the DNS port: %w", err)
		}
	}

	lo, hi, err := port.ParseRange(c.settings.Get().Ports)
	if err != nil {
		return err
	}

	p, err := port.Reserve(ctx, c.store,
		port.Want{Owner: proxyOwner, Name: dnsUnitName, Prefer: set.DNSPort, Recheck: true}, lo, hi)
	if err != nil {
		return fmt.Errorf("DNS port: %w", err)
	}

	pe, err := c.pinEngine(ctx, contract.RunContainer)
	if err != nil {
		return err
	}

	if err = os.MkdirAll(c.dnsDir(), dnsDirMode); err != nil {
		return fmt.Errorf("create %s: %w", c.dnsDir(), err)
	}

	if err = c.writeCorefile(ctx, p); err != nil {
		return err
	}

	h, err := pe.engine.Start(ctx, c.dnsUnit(pe.endpoint, p))
	if err != nil {
		return fmt.Errorf("start the DNS server: %w", err)
	}

	return c.writeDNS(dnsRecord{
		Engine: pe.name, Endpoint: pe.endpoint, Handle: h, Layout: dnsLayout, Want: set.DNSPort, Port: p,
	})
}

// removeDNS removes the DNS container, and forgets it and its port.
func (c *Core) removeDNS(ctx context.Context, rec *dnsRecord) error {
	if rec == nil {
		return nil
	}

	engine, err := c.engine(rec.Engine)
	if err != nil {
		return err
	}

	u := c.dnsUnit(rec.Endpoint, rec.Port)

	state, err := engine.Status(ctx, u, rec.Handle)
	if err != nil {
		return err
	}

	if state != contract.UnitMissing {
		if err = engine.Remove(ctx, u, rec.Handle); err != nil {
			return err
		}
	}

	if err = os.Remove(filepath.Join(c.dnsDir(), "state.json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("forget the DNS container: %w", err)
	}

	if err = c.store.Q().DeletePort(ctx, db.DeletePortParams{Owner: proxyOwner, Name: dnsUnitName}); err != nil {
		return fmt.Errorf("forget the DNS port: %w", err)
	}

	return nil
}

// removeDNSContainer removes the DNS server's container but keeps its record and port, so it starts again where it
// listened, which the system's resolver points at; it reports whether the server ran.
func (c *Core) removeDNSContainer(ctx context.Context) (bool, error) {
	rec := c.readDNS()
	if rec == nil {
		return false, nil
	}

	running, err := c.dnsRunning(ctx, rec)
	if err != nil || !running {
		return false, err
	}

	engine, err := c.engine(rec.Engine)
	if err != nil {
		return false, err
	}

	return true, engine.Remove(ctx, c.dnsUnit(rec.Endpoint, rec.Port), rec.Handle)
}

// DNS implements [contract.Core].
func (c *Core) DNS(ctx context.Context) (contract.DNSStatus, error) {
	set, dns := c.proxySettings(), c.dnsSettings()
	status := contract.DNSStatus{
		Needed: dns.NeedsServer(set), Domain: set.Domain, Domains: []contract.DNSDomain{}, Notes: dnsNotes(set, dns),
	}

	// The settings page previews LAN URLs before they are chosen, so the address is reported whatever ip says.
	status.LANIP, _ = lanIP()

	p := c.dnsPort(ctx)

	if rec := c.readDNS(); rec != nil && status.Needed {
		// An engine that cannot answer (Docker not running) means the server does not run.
		if running, err := c.dnsRunning(ctx, rec); err == nil && running {
			status.Running, p = true, rec.Port
		}
	}

	status.Port = p

	var hosts []string

	if len(dns.Domains) > 0 {
		var err error

		if hosts, err = c.workspaceHosts(ctx); err != nil {
			return status, err
		}
	}

	status.Domains = dnsRows(runtime.GOOS, set, dns, hosts, p)

	if !status.Needed {
		return status, nil
	}

	missing := lo.FilterMap(status.Domains, func(d contract.DNSDomain, _ int) (string, bool) {
		return d.Name, !d.Resolver
	})
	status.Resolver = len(missing) == 0

	if !status.Resolver {
		if status.Runs = resolverSetup(runtime.GOOS, missing, p); status.Runs != "" {
			status.Setup = dnsSetupCommand
		}
	}

	return status, nil
}

// dnsRows are the domains the DNS server answers: the proxy's, when its domain needs the server, then those added,
// each with the names workspaces use under it and whether this machine's resolver sends it to the server on port p.
func dnsRows(
	goos string,
	set config.ProxySettings,
	dns config.DNSSettings,
	hosts []string,
	p int,
) []contract.DNSDomain {
	rows := []contract.DNSDomain{}

	if set.NeedsDNS() {
		rows = append(rows, contract.DNSDomain{
			Name: set.Domain, Default: true, Names: []string{}, Resolver: resolverReady(goos, set.Domain, p),
		})
	}

	zones := zonesFor(dns.Names(), hosts)

	for _, d := range dns.Domains {
		z := zones[slices.IndexFunc(zones, func(z dnsZone) bool { return z.domain == d.Name })]
		row := contract.DNSDomain{
			Name: d.Name, Template: d.Template, Names: append([]string{}, z.names...),
			Resolver: resolverReady(goos, d.Name, p),
		}

		if resolverExists(goos, d.Name) {
			row.Remove = resolverRemove(goos, d.Name)
		}

		rows = append(rows, row)
	}

	return rows
}

// dnsNotes warn about DNS settings that work but surprise: a domain that is registrable, whose real names a workspace's
// name may hide on this machine, and a domain browsers force HTTPS for, over a scheme that is plain HTTP.
func dnsNotes(set config.ProxySettings, dns config.DNSSettings) []string {
	var notes []string

	for _, d := range dns.Names() {
		if config.Registrable(d) {
			notes = append(notes, fmt.Sprintf("%s is a registrable domain: a name that a workspace uses under it "+
				"hides the real name of the same depth on this machine. A subdomain such as dev.%s hides none of "+
				"the real names", d, d))
		}
	}

	if set.Address == config.AddressDomain && !set.HTTPS {
		var tlds []string

		for _, d := range append([]string{set.Domain}, dns.Names()...) {
			if tld := d[strings.LastIndex(d, ".")+1:]; config.HSTSPreloaded(d) && !slices.Contains(tlds, tld) {
				tlds = append(tlds, tld)
				notes = append(notes, fmt.Sprintf("browsers refuse plain HTTP for names under .%s; "+
					"turn https on for public URLs there", tld))
			}
		}
	}

	return notes
}
