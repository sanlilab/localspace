// Package env assembles a service's environment: the template's env, the workspace's overrides and --env flags,
// with every reference resolved for this consumer.
package env

import (
	"cmp"
	"maps"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/ref"
	"github.com/sanlilab/localspace/internal/core/remote"
	"github.com/sanlilab/localspace/internal/core/template"
)

// Target kinds.
const (
	KindService  = "service"
	KindResource = "resource"
)

// CAFileVar names the built-in variable that holds the path of the proxy's local CA certificate.
const (
	CAFileVar = "LOCALSPACE_CA_FILE"
	// NodeCAVar names the one file of extra CAs Node reads.
	NodeCAVar = "NODE_EXTRA_CA_CERTS"
)

const (
	loopback4 = "127.0.0.1"
	loopback6 = "::1"
)

// Input is what a service's env is built from.
type Input struct {
	Template template.Template
	Service  string
	// Consumer is how Service runs, which decides the addresses it gets.
	Consumer contract.RunKind
	// HostAlias is how the consumer's containers reach the host, such as host.docker.internal.
	HostAlias string
	Workspace Workspace
	// Targets are every service and resource references may name, Service included.
	Targets map[string]Target
	// Secret resolves ${secret:path}.
	Secret func(path string) (string, error)
	// Overrides are the workspace's recorded overrides; Flags are this run's --env flags.
	Overrides map[string]string
	Flags     map[string]string
	// PublicURL is a service's public URL; PublicPort is its public port: the proxy's in domain mode, the
	// service's own in ip mode.
	PublicURL  func(service string) string
	PublicPort func(service string) int
	// CAFile is the proxy's local CA certificate as the consumer sees it: a host path for a process, the mounted
	// path for a container; "" when there is none.
	CAFile string
	// NodeCAFile is the file NODE_EXTRA_CA_CERTS names when the service needs more than CAFile in it: the CAs a
	// process inherits in that variable from the user's environment, then CAFile. "" means CAFile.
	NodeCAFile string
}

// Workspace is what ${workspace.*} reads.
type Workspace struct {
	Name string
	Slug string
}

// Target is a service or resource a reference can name.
type Target struct {
	Kind string
	// Run is how the target runs; an instance resource is a container.
	Run contract.RunKind
	// Alias is the target's name on its network.
	Alias string
	// Port is the port the target listens on in its container, or on the host for a process.
	Port     int
	HostPort int
	// Loopback is the address the target answered on: 127.0.0.1 or ::1.
	Loopback string
	// Server is set for a database-isolation resource: the shared server it lives on.
	Server *Server
	// Refs are a resource's attributes as a consumer at an address sees them.
	Refs func(contract.Address) map[string]string
	// Attrs are the values, as the template writes them, of the extra attributes a service has when it runs here.
	Attrs map[string]string
	// Remote is set for a service or resource that runs elsewhere: references read its URL and attributes, and
	// every consumer gets them as they are, whatever the consumer runs as.
	Remote *Remote
	// Linked is set for a service of another workspace that an external part reaches: the consumer reaches it
	// through the host, url and host read as internal_url and internal_host, and PublicURL and PublicPort are its own.
	Linked     bool
	PublicURL  string
	PublicPort int
	// Problem is set when the target cannot be read now; a reference to it fails with it.
	Problem string
	// Ports map the extra container ports a container service publishes to their host ports.
	Ports map[int]int
}

// Remote is the URL and attributes of a service or resource that runs elsewhere, as the template or the workspace
// writes them: they may hold ${secret:...} and ${env:...}.
type Remote struct {
	URL   string
	Attrs map[string]string
}

// Server is a shared resource server.
type Server struct {
	// Alias and Port are how containers reach a server localspace runs; Alias is "" for the user's own server.
	Alias string
	Port  int
	// Host and HostPort are how the host reaches the server.
	Host     string
	HostPort int
}

// Build returns the service's env sorted by name. Secret values are marked but not masked.
func Build(in Input) ([]contract.EnvVar, error) {
	b := builder{in: in, vars: map[string]contract.EnvVar{}}

	svc := in.Template.Services[in.Service]
	for _, layer := range []map[string]string{svc.Env, in.Overrides, in.Flags} {
		for _, key := range slices.Sorted(maps.Keys(layer)) {
			if err := b.set(key, layer[key]); err != nil {
				return nil, err
			}
		}
	}

	self := in.Targets[in.Service]

	port := self.Port
	if in.Consumer == contract.RunProcess {
		port = self.HostPort
	}

	if port > 0 {
		b.vars["PORT"] = contract.EnvVar{Name: "PORT", Value: strconv.Itoa(port)}
	}

	b.vars["LOCALSPACE_WORKSPACE"] = contract.EnvVar{Name: "LOCALSPACE_WORKSPACE", Value: in.Workspace.Name}
	b.vars["LOCALSPACE_SERVICE"] = contract.EnvVar{Name: "LOCALSPACE_SERVICE", Value: in.Service}

	if in.CAFile != "" {
		b.vars[CAFileVar] = contract.EnvVar{Name: CAFileVar, Value: in.CAFile}

		// Node adds this file to its built-in CAs; the variables other runtimes read replace their bundle, so
		// those are left to the service to set from LOCALSPACE_CA_FILE.
		if _, own := b.vars[NodeCAVar]; !own {
			b.vars[NodeCAVar] = contract.EnvVar{Name: NodeCAVar, Value: cmp.Or(in.NodeCAFile, in.CAFile)}
		}
	}

	out := lo.Map(slices.Sorted(maps.Keys(b.vars)), func(name string, _ int) contract.EnvVar { return b.vars[name] })

	return out, nil
}

type builder struct {
	in   Input
	vars map[string]contract.EnvVar
	// secret is set while a value expands when a secret went into it.
	secret bool
}

func (b *builder) set(key, value string) error {
	b.secret = false

	expanded, err := ref.Expand(value, b.resolve)
	if err != nil {
		return contract.Errorf(contract.Invalid, "%s %s: %w", b.in.Service, key, err)
	}

	b.vars[key] = contract.EnvVar{Name: key, Value: expanded, Secret: b.secret}

	return nil
}

// plain expands a value that stands alone, an attribute or a remote's URL, which holds secrets and variables only.
func (b *builder) plain(value string) (string, error) {
	out, secret, err := Plain(value, b.in.Secret)
	b.secret = b.secret || secret

	return out, err
}

// Plain expands the ${secret:...} and ${env:...} references in value, which stands alone, such as the URL of a
// remote; it reports whether a secret went into the result. Any other reference is an error.
func Plain(value string, secret func(path string) (string, error)) (string, bool, error) {
	secretUsed := false

	out, err := ref.Expand(value, func(r ref.Ref) (string, error) {
		switch r.Kind {
		case ref.Secret:
			if secret == nil {
				return "", contract.Errorf(contract.Unavailable, "no secret store to resolve %s", r.Raw)
			}

			secretUsed = true

			return secret(r.Path)
		case ref.Env:
			v, ok := os.LookupEnv(r.Name)
			if !ok {
				return "", contract.Errorf(contract.Invalid, "env %s is not set", r.Name)
			}

			return v, nil
		default:
			return "", contract.Errorf(
				contract.Invalid,
				"%s: a remote or an attribute may use ${secret:...} and ${env:...} only",
				r.Raw,
			)
		}
	})

	return out, secretUsed, err
}

func (b *builder) resolve(r ref.Ref) (string, error) {
	switch r.Kind {
	case ref.Secret, ref.Env:
		return b.plain(r.Raw)
	case ref.Workspace:
		if r.Attr == "slug" {
			return b.in.Workspace.Slug, nil
		}

		return b.in.Workspace.Name, nil
	}

	t, ok := b.in.Targets[r.Name]
	if !ok {
		return "", contract.Errorf(contract.Invalid, "%s: unknown service or resource %s", r.Raw, r.Name)
	}

	if t.Problem != "" {
		return "", contract.Errorf(contract.Unavailable, "%s: %s", r.Raw, t.Problem)
	}

	if t.Remote != nil {
		return b.remoteAttr(r, t.Remote)
	}

	if t.Linked {
		return b.linkedAttr(r, t)
	}

	addr := Address(b.in.Consumer, b.in.HostAlias, t)

	if t.Kind == KindResource {
		v, found := t.Refs(addr)[r.Attr]
		if !found {
			return "", contract.Errorf(contract.Invalid, "%s: resource %s has no %s", r.Raw, r.Name, r.Attr)
		}

		return v, nil
	}

	if base, isWS := webSocketBase(r.Attr); isWS {
		return b.webSocket(r, base)
	}

	switch r.Attr {
	case "internal_url":
		return "http://" + net.JoinHostPort(addr.Host, strconv.Itoa(addr.Port)), nil
	case "internal_host":
		return addr.Host, nil
	case "port":
		return strconv.Itoa(addr.Port), nil
	case "public_url":
		if b.in.PublicURL == nil {
			return "", contract.Errorf(contract.Unavailable, "%s: no proxy gives public URLs", r.Raw)
		}

		return b.in.PublicURL(r.Name), nil
	case "public_port":
		if b.in.PublicPort == nil {
			return "", contract.Errorf(contract.Unavailable, "%s: no proxy gives public ports", r.Raw)
		}

		return strconv.Itoa(b.in.PublicPort(r.Name)), nil
	default:
		if p, isPort := strings.CutPrefix(r.Attr, "ports."); isPort {
			return b.publishedPort(r, t, p)
		}

		raw, listed := t.Attrs[r.Attr]
		if !listed {
			return "", contract.Errorf(contract.Invalid, "%s: service %s has no %s", r.Raw, r.Name, r.Attr)
		}

		return b.plain(raw)
	}
}

// webSocketBase is the URL attribute that WebSocket attribute attr turns into a ws or wss URL.
func webSocketBase(attr string) (string, bool) {
	switch attr {
	case remote.WebSocketURL:
		return remote.PublicURL, true
	case remote.InternalWebSocketURL:
		return remote.InternalURL, true
	default:
		return "", false
	}
}

// webSocket is reference r, a WebSocket attribute, read as attribute base with the scheme ws or wss.
func (b *builder) webSocket(r ref.Ref, base string) (string, error) {
	plain := r
	plain.Attr = base

	v, err := b.resolve(plain)
	if err != nil {
		return "", err
	}

	ws, ok := remote.WebSocket(v)
	if !ok {
		return "", contract.Errorf(contract.Invalid, "%s: %s is not an http or https URL", r.Raw, v)
	}

	return ws, nil
}

// linkedAttr is attribute r of a service of another workspace, which its consumer reaches through the host.
func (b *builder) linkedAttr(r ref.Ref, t Target) (string, error) {
	if base, isWS := webSocketBase(r.Attr); isWS {
		return b.webSocket(r, base)
	}

	addr := Address(b.in.Consumer, b.in.HostAlias, t)

	switch r.Attr {
	case "internal_url", "url":
		return "http://" + net.JoinHostPort(addr.Host, strconv.Itoa(addr.Port)), nil
	case "internal_host", "host":
		return addr.Host, nil
	case "port":
		return strconv.Itoa(addr.Port), nil
	case "public_url":
		return t.PublicURL, nil
	case "public_port":
		return strconv.Itoa(t.PublicPort), nil
	default:
		raw, listed := t.Attrs[r.Attr]
		if !listed {
			return "", contract.Errorf(contract.Invalid, "%s: the service that %s reaches has no %s", r.Raw, r.Name,
				r.Attr)
		}

		return b.plain(raw)
	}
}

// remoteAttr is attribute r of a service or resource that runs elsewhere: what its attributes list, else what its
// URL gives.
func (b *builder) remoteAttr(r ref.Ref, rm *Remote) (string, error) {
	if raw, listed := rm.Attrs[r.Attr]; listed {
		return b.plain(raw)
	}

	url, err := b.plain(rm.URL)
	if err != nil {
		return "", err
	}

	if v, ok := remote.Derive(url)[r.Attr]; ok {
		return v, nil
	}

	return "", contract.Errorf(contract.Invalid, "%s: the remote of %s gives no %s", r.Raw, r.Name, r.Attr)
}

// Address is how a consumer that runs as consumer reaches t; hostAlias is how the consumer's containers
// reach the host.
func Address(consumer contract.RunKind, hostAlias string, t Target) contract.Address {
	if s := t.Server; s != nil {
		switch {
		case consumer == contract.RunProcess:
			return contract.Address{Host: s.Host, Port: s.HostPort}
		case s.Alias != "":
			return contract.Address{Host: s.Alias, Port: s.Port}
		default:
			return contract.Address{Host: hostFromContainer(s.Host, hostAlias), Port: s.HostPort}
		}
	}

	if consumer == contract.RunProcess {
		host := loopback4
		if t.Loopback == loopback6 {
			host = loopback6
		}

		return contract.Address{Host: host, Port: t.HostPort}
	}

	if t.Run == contract.RunProcess {
		return contract.Address{Host: hostAlias, Port: t.HostPort}
	}

	return contract.Address{Host: t.Alias, Port: t.Port}
}

// hostFromContainer rewrites a host's loopback name to the alias containers reach the host by.
func hostFromContainer(host, hostAlias string) string {
	switch strings.ToLower(host) {
	case "localhost", loopback4, loopback6:
		return hostAlias
	default:
		return host
	}
}

// Mask hides the values of secret variables unless reveal is set.
func Mask(vars []contract.EnvVar, reveal bool) []contract.EnvVar {
	if reveal {
		return vars
	}

	out := make([]contract.EnvVar, len(vars))
	for i, v := range vars {
		if v.Secret {
			v.Value = contract.Masked
		}

		out[i] = v
	}

	return out
}

// Map turns vars into a name → value map, as engines take env.
func Map(vars []contract.EnvVar) map[string]string {
	return lo.SliceToMap(vars, func(v contract.EnvVar) (string, string) { return v.Name, v.Value })
}

// publishedPort is the port by which the consumer reaches container port p that service t publishes: the port
// itself on t's network, its host port from the host.
func (b *builder) publishedPort(r ref.Ref, t Target, p string) (string, error) {
	n, err := strconv.Atoi(p)

	host, published := t.Ports[n]
	if err != nil || !published {
		return "", contract.Errorf(contract.Invalid, "%s: service %s does not publish %s", r.Raw, r.Name, p)
	}

	if b.in.Consumer == contract.RunContainer && t.Run == contract.RunContainer {
		return p, nil
	}

	return strconv.Itoa(host), nil
}
