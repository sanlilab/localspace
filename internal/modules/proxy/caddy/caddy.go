// Package caddy is the built-in proxy: Caddy in a container that localspace starts itself, serving
// http://<service>.<workspace>.localhost:<port> and, for templates with https: true, HTTPS from Caddy's local CA.
// localspace owns the whole configuration file; Caddy only realizes its routes.
package caddy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the proxy is provided under.
const ServiceName = "proxy.caddy"

const (
	owner      = "proxy"
	unitName   = "caddy"
	configName = "caddy.json"
	dirMode    = 0o700
	// fileMode lets the container's caddy user read the bind-mounted configuration; it holds no secrets.
	fileMode   = 0o644
	hostAlias  = "host.docker.internal"
	adminAddr  = "localhost:2019"
	caPath     = "/data/caddy/pki/authorities/local/root.crt"
	notFound   = 404
	linux      = "linux"
	httpScheme = "http"
)

// Module plugs the proxy into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides the proxy, which runs on the docker engine.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamed(r.Injector(), ServiceName, func(i do.Injector) (contract.Proxy, error) {
		settings, err := config.Load()
		if err != nil {
			return nil, err
		}

		home, err := config.Home()
		if err != nil {
			return nil, err
		}

		engine, err := do.InvokeNamed[contract.Engine](i, "engine.docker")
		if err != nil {
			return nil, contract.Errorf(contract.Unavailable, "the caddy proxy runs on engine.docker: %w", err)
		}

		return &Proxy{
			engine: engine, dir: filepath.Join(home, "proxy"), home: home,
			httpPort: settings.Proxy.HTTPPort, httpsPort: settings.Proxy.HTTPSPort,
		}, nil
	})

	return nil
}

// Proxy implements [contract.Proxy] with a Caddy container.
type Proxy struct {
	engine    contract.Engine
	dir       string
	home      string
	httpPort  int
	httpsPort int
}

// URL implements [contract.Proxy].
func (p *Proxy) URL(host string, tls bool) string {
	if tls {
		return "https://" + net.JoinHostPort(host, strconv.Itoa(p.httpsPort))
	}

	return "http://" + net.JoinHostPort(host, strconv.Itoa(p.httpPort))
}

// Upstream implements [contract.Proxy]: on Linux Caddy shares the host's network and dials the loopback address
// that answered; elsewhere it reaches the host through the engine's host alias.
func (p *Proxy) Upstream(loopback string, hostPort int) contract.Address {
	if runtime.GOOS == linux {
		return contract.Address{Host: loopback, Port: hostPort}
	}

	return contract.Address{Host: hostAlias, Port: hostPort}
}

func (p *Proxy) unit(ctx context.Context) (contract.Unit, error) {
	endpoint, err := p.engine.Endpoint(ctx)
	if err != nil {
		return contract.Unit{}, err
	}

	u := contract.Unit{
		Owner: owner, Name: unitName, Endpoint: endpoint, Image: "caddy:2",
		Command: "caddy run --config /etc/caddy/" + configName,
		Mounts: []contract.Mount{
			{Source: p.dir, Target: "/etc/caddy", Bind: true, ReadOnly: true},
			{Source: "localspace-proxy-data", Target: "/data"},
		},
	}

	if runtime.GOOS == linux {
		u.HostNetwork = true
	} else {
		u.Publish = []int{p.httpPort, p.httpsPort}
	}

	return u, nil
}

func (p *Proxy) handleFile() string { return filepath.Join(p.dir, "handle.json") }

func (p *Proxy) handle() contract.Handle {
	b, err := os.ReadFile(p.handleFile())
	if err != nil {
		return nil
	}

	var h contract.Handle
	if json.Unmarshal(b, &h) != nil {
		return nil
	}

	return h
}

// Apply implements [contract.Proxy].
func (p *Proxy) Apply(ctx context.Context, routes []contract.Route) error {
	if err := os.MkdirAll(p.dir, dirMode); err != nil {
		return fmt.Errorf("create %s: %w", p.dir, err)
	}

	cfg, err := json.MarshalIndent(p.config(routes), "", "  ")
	if err != nil {
		return fmt.Errorf("encode the caddy configuration: %w", err)
	}

	if err = os.WriteFile(filepath.Join(p.dir, configName), cfg, fileMode); err != nil {
		return fmt.Errorf("write the caddy configuration: %w", err)
	}

	h := p.handle()
	if h == nil && len(routes) == 0 {
		return nil // never started and nothing to serve
	}

	u, err := p.unit(ctx)
	if err != nil {
		return err
	}

	status := contract.UnitMissing
	if h != nil {
		if status, err = p.engine.Status(ctx, u, h); err != nil {
			return err
		}
	}

	if status == contract.UnitRunning {
		return p.reload(ctx, u, h)
	}

	if len(routes) == 0 {
		return nil
	}

	if h, err = p.engine.Start(ctx, u); err != nil {
		return fmt.Errorf("start the proxy: %w", err)
	}

	b, err := json.Marshal(h)
	if err != nil {
		return fmt.Errorf("encode the proxy's handle: %w", err)
	}

	if err = os.WriteFile(p.handleFile(), b, fileMode); err != nil {
		return fmt.Errorf("record the proxy's handle: %w", err)
	}

	return nil
}

func (p *Proxy) reload(ctx context.Context, u contract.Unit, h contract.Handle) error {
	var out bytes.Buffer

	code, err := p.engine.Exec(ctx, u, h, []string{"caddy", "reload", "--config", "/etc/caddy/" + configName},
		contract.Stdio{Out: &out, Err: &out})
	if err != nil {
		return err
	}

	if code != 0 {
		return fmt.Errorf("reload the proxy: %s", out.String())
	}

	return nil
}

type object = map[string]any

// config is Caddy's JSON configuration for routes: an http server with every route, an https server with the
// TLS ones, certificates from Caddy's local CA, and a 404 for any other host.
func (p *Proxy) config(routes []contract.Route) object {
	var plain, secure []any

	var tlsHosts []string

	for _, r := range routes {
		route := object{
			"match":    []any{object{"host": []string{r.Host}}},
			"handle":   []any{object{"handler": "reverse_proxy", "upstreams": []any{object{"dial": dial(r.Upstream)}}}},
			"terminal": true,
		}

		plain = append(plain, route)

		if r.TLS {
			secure = append(secure, route)
			tlsHosts = append(tlsHosts, r.Host)
		}
	}

	const listenKey = "listen"

	fallback := object{"handle": []any{object{
		"handler": "static_response", "status_code": notFound, "body": "no localspace service at this address\n",
	}}}

	servers := object{
		httpScheme: object{
			listenKey: []string{":" + strconv.Itoa(p.httpPort)}, "routes": append(plain, fallback),
			"automatic_https": object{"disable": true},
		},
	}

	cfg := object{"admin": object{listenKey: adminAddr}}
	apps := object{"http": object{"http_port": p.httpPort, "https_port": p.httpsPort, "servers": servers}}

	if len(secure) > 0 {
		servers["https"] = object{
			listenKey: []string{":" + strconv.Itoa(p.httpsPort)}, "routes": append(secure, fallback),
			"automatic_https": object{"disable_redirects": true},
		}
		apps["tls"] = object{"automation": object{"policies": []any{
			object{"subjects": tlsHosts, "issuers": []any{object{"module": "internal"}}},
		}}}
	}

	cfg["apps"] = apps

	return cfg
}

func dial(a contract.Address) string {
	return net.JoinHostPort(a.Host, strconv.Itoa(a.Port))
}

// TrustCA implements [contract.Proxy].
func (p *Proxy) TrustCA(ctx context.Context) (contract.CATrust, error) {
	u, err := p.unit(ctx)
	if err != nil {
		return contract.CATrust{}, err
	}

	h := p.handle()
	if h == nil {
		return contract.CATrust{}, contract.Errorf(contract.Conflict,
			"the proxy has not run yet; lo up a workspace from a template with https: true first")
	}

	var cert, errOut bytes.Buffer

	code, err := p.engine.Exec(ctx, u, h, []string{"cat", caPath}, contract.Stdio{Out: &cert, Err: &errOut})
	if err != nil {
		return contract.CATrust{}, err
	}

	if code != 0 {
		return contract.CATrust{}, contract.Errorf(contract.Conflict,
			"the proxy has no local CA yet; lo up a workspace from a template with https: true first: %s",
			errOut.String())
	}

	dir := filepath.Join(p.home, "ca")
	if err = os.MkdirAll(dir, dirMode); err != nil {
		return contract.CATrust{}, fmt.Errorf("create %s: %w", dir, err)
	}

	path := filepath.Join(dir, "root.crt")
	if err = os.WriteFile(path, cert.Bytes(), fileMode); err != nil && !errors.Is(err, fs.ErrExist) {
		return contract.CATrust{}, fmt.Errorf("write %s: %w", path, err)
	}

	command := "sudo cp " + path + " /usr/local/share/ca-certificates/localspace.crt && sudo update-ca-certificates"
	if runtime.GOOS == "darwin" {
		command = "sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain " + path
	}

	return contract.CATrust{Path: path, Command: command}, nil
}
