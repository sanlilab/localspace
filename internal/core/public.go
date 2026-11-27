package core

import (
	"context"
	"net"
	"strconv"
	"strings"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// hostName is the host name of a service of a workspace as the settings write it: the host pattern with the
// service and the workspace in place, then the domain.
func hostName(set config.ProxySettings, service, workspace string) string {
	h := strings.NewReplacer("{service}", service, "{workspace}", workspace).Replace(set.Host)

	return h + "." + set.Domain
}

// lanIP is the machine's LAN address: the first private IPv4 address of an interface that is up and is not a
// container, VM or tunnel interface.
func lanIP() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", contract.Errorf(contract.Unavailable, "list network interfaces: %w", err)
	}

	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || isVirtual(ifc.Name) {
			continue
		}

		addrs, addrErr := ifc.Addrs()
		if addrErr != nil {
			continue
		}

		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok {
				if ip4 := ipnet.IP.To4(); ip4 != nil && ip4.IsPrivate() {
					return ip4.String(), nil
				}
			}
		}
	}

	return "", contract.Errorf(contract.Unavailable,
		"no LAN address found: no network interface that is up has a private IPv4 address")
}

// isVirtual reports whether an interface name is one of those that connect containers, VMs and tunnels, not the
// LAN.
func isVirtual(name string) bool {
	for _, prefix := range []string{
		"lo", "docker", "br-", "veth", "virbr", "bridge", "utun", "vmenet", "awdl", "llw", "ap",
	} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}

	return false
}

// ipHost is the address public URLs use in ip mode.
func ipHost(set config.ProxySettings) (string, error) {
	if set.IP == config.IPLAN {
		return lanIP()
	}

	return loopback4, nil
}

// bindHost is the LAN address a container's port is also published on: only in ip mode with ip: lan.
func bindHost(set config.ProxySettings) string {
	if set.Address != config.AddressIP || set.IP != config.IPLAN {
		return ""
	}

	ip, err := lanIP()
	if err != nil {
		return ""
	}

	return ip
}

// urlOf is the public URL of a service: its host on the proxy in domain mode, its own host port in ip mode. It is
// empty when the proxy is unavailable, or in ip mode before the service has a port or when there is no LAN address.
func (c *Core) urlOf(ctx context.Context, set config.ProxySettings, host string, tls bool, hostPort int) string {
	if set.Address == config.AddressIP {
		ip, err := ipHost(set)
		if err != nil || hostPort == 0 {
			return ""
		}

		return "http://" + net.JoinHostPort(ip, strconv.Itoa(hostPort))
	}

	p, err := c.proxy()
	if err != nil {
		return ""
	}

	return p.URL(host, tls, c.proxyPorts(ctx))
}

// unitOfService is the unit that runs service name as l sees it, in a shared instance or its own.
func unitOfService(l *loaded, name string) db.Unit {
	if p, ok := l.shared[name]; ok && p.hasUnit {
		return p.unit
	}

	return l.units[name]
}

// hostPortOf is the host port of service name as l sees it, in a shared instance or its own.
func hostPortOf(l *loaded, name string) int {
	return int(unitOfService(l, name).HostPort.Int64)
}

// publicURL is the address the browser uses for service name of l.
func (c *Core) publicURL(ctx context.Context, l *loaded, name string) string {
	set := c.proxySettings()

	return c.urlOf(ctx, set, hostOf(set, l, name), l.t.TLS(set.HTTPS), hostPortOf(l, name))
}

// publicPort is the port of service name's public URL: the proxy's in domain mode, the service's own in ip mode.
func (c *Core) publicPort(ctx context.Context, l *loaded, name string) int {
	set := c.proxySettings()
	if set.Address == config.AddressIP {
		return hostPortOf(l, name)
	}

	ports := c.proxyPorts(ctx)
	if l.t.TLS(set.HTTPS) {
		return ports.HTTPS
	}

	return ports.HTTP
}

// publicAddr is the public URL of a service as a view shows it: Public is the one a running service
// was started with, else the one it gets when it starts; Next is the one a restart gives a running service whose
// settings changed since it started.
type publicAddr struct {
	Public, Next string
}

// served is the address of unit u given now, the URL the current settings make for it. Units started before URLs
// were recorded have none, and show now.
func served(u db.Unit, now string) publicAddr {
	if u.Status != contract.UnitRunning || u.PublicUrl == "" {
		return publicAddr{Public: now}
	}

	if now == "" || now == u.PublicUrl {
		return publicAddr{Public: u.PublicUrl}
	}

	return publicAddr{Public: u.PublicUrl, Next: now}
}

// addresses are the addresses of the exposed services of l, its own and those of the shared instances it uses.
func (c *Core) addresses(ctx context.Context, l *loaded) map[string]publicAddr {
	out := map[string]publicAddr{}

	for name, s := range l.t.Services {
		if s.Expose {
			out[name] = served(unitOfService(l, name), c.publicURL(ctx, l, name))
		}
	}

	return out
}

// rowAddresses are the addresses of a workspace's exposed services given its template t and units.
func (c *Core) rowAddresses(
	ctx context.Context,
	row db.Workspace,
	t template.Template,
	units []db.Unit,
) map[string]publicAddr {
	l := &loaded{row: row, t: t, units: make(map[string]db.Unit, len(units))}
	for _, u := range units {
		l.units[u.Name] = u
	}

	return c.addresses(ctx, l)
}

// example is a public URL as the settings make it, for the settings page.
func (c *Core) example(ctx context.Context, set config.ProxySettings) string {
	const (
		service  = "booking"
		hostPort = 20000
	)

	if set.Address == config.AddressIP {
		ip, err := ipHost(set)
		if err != nil {
			return ""
		}

		return "http://" + net.JoinHostPort(ip, strconv.Itoa(hostPort))
	}

	ports := c.proxyPorts(ctx)
	host := hostName(set, service, "shop-a")

	if set.HTTPS {
		return "https://" + net.JoinHostPort(host, strconv.Itoa(ports.HTTPS))
	}

	return "http://" + net.JoinHostPort(host, strconv.Itoa(ports.HTTP))
}
