package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/port"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

const (
	dnsUnitName = "dns"
	// dnsImage is CoreDNS, which answers every name under the domain with 127.0.0.1.
	dnsImage   = "coredns/coredns:1.12.4"
	dnsDirMode = 0o755 // the container's user must read it; it holds no secrets
	dnsFile    = 0o644
	dnsConf    = "/etc/coredns"
	// dnsSetupCommand is what someone runs, once, to send the domain's names to the DNS server.
	dnsSetupCommand = "lo proxy dns setup"
)

// dnsRecord is what localspace remembers of the DNS container it started.
type dnsRecord struct {
	Engine   string          `json:"engine"`
	Endpoint string          `json:"endpoint"`
	Handle   contract.Handle `json:"handle"`
	Domain   string          `json:"domain"`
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

// corefile is CoreDNS's configuration: every name under domain is 127.0.0.1, with an empty answer for IPv6 so
// resolvers that ask for AAAA first do not wait; every other name is refused.
func corefile(domain string, p int) string {
	return fmt.Sprintf(`%s:%d {
    template IN A {
        answer "{{ .Name }} 60 IN A 127.0.0.1"
    }
    template IN AAAA {
        rcode NOERROR
    }
    errors
}
`, domain, p)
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

// reconcileDNS brings the DNS container in step with the settings: gone when the domain needs none, and, when start
// is set or it runs already, running for the current domain on the current port. Without start a stopped or missing
// container stays so, as the proxy does with no routes.
func (c *Core) reconcileDNS(ctx context.Context, start bool) error {
	err := c.reconcileDNSUnit(ctx, start)
	if err != nil {
		return contract.Errorf(contract.Unavailable, "dns: %w", err)
	}

	return nil
}

func (c *Core) reconcileDNSUnit(ctx context.Context, start bool) error {
	set := c.proxySettings()
	rec := c.readDNS()

	if !set.NeedsDNS() {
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

	if running && rec.Domain == set.Domain && rec.Want == set.DNSPort {
		return nil
	}

	if running {
		// Started for another domain or port: replace it. Its own port looks busy until it is gone.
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

	lo, hi, err := port.ParseRange(c.settings.Ports)
	if err != nil {
		return err
	}

	p, err := port.Reserve(ctx, c.store,
		port.Want{Owner: proxyOwner, Name: dnsUnitName, Prefer: set.DNSPort, Recheck: true}, lo, hi)
	if err != nil {
		return fmt.Errorf("DNS port: %w", err)
	}

	engineName, endpoint, err := c.pinEngine(ctx, contract.RunContainer)
	if err != nil {
		return err
	}

	engine, err := c.engine(engineName)
	if err != nil {
		return err
	}

	if err = os.MkdirAll(c.dnsDir(), dnsDirMode); err != nil {
		return fmt.Errorf("create %s: %w", c.dnsDir(), err)
	}

	if err = os.WriteFile(filepath.Join(c.dnsDir(), "Corefile"), []byte(corefile(set.Domain, p)), dnsFile); err != nil {
		return fmt.Errorf("write the Corefile: %w", err)
	}

	h, err := engine.Start(ctx, c.dnsUnit(endpoint, p))
	if err != nil {
		return fmt.Errorf("start the DNS server: %w", err)
	}

	return c.writeDNS(dnsRecord{
		Engine: engineName, Endpoint: endpoint, Handle: h, Domain: set.Domain, Want: set.DNSPort, Port: p,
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
	set := c.proxySettings()
	status := contract.DNSStatus{Needed: set.NeedsDNS(), Domain: set.Domain}

	// The settings page previews LAN URLs before they are chosen, so the address is reported whatever ip says.
	status.LANIP, _ = lanIP()

	if !status.Needed {
		return status, nil
	}

	p := c.dnsPort(ctx)

	if rec := c.readDNS(); rec != nil {
		// An engine that cannot answer (Docker not running) means the server does not run.
		if running, err := c.dnsRunning(ctx, rec); err == nil && running {
			status.Running, p = true, rec.Port
		}
	}

	status.Resolver = resolverReady(runtime.GOOS, set.Domain, p)
	if !status.Resolver {
		if status.Runs = resolverSetup(runtime.GOOS, set.Domain, p); status.Runs != "" {
			status.Setup = dnsSetupCommand
		}
	}

	return status, nil
}
