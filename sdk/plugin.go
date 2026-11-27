package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"

	"github.com/sanlilab/localspace/sdk/pluginv1"
)

// Extension points a plugin can provide.
const (
	PointEngine   = "engine"
	PointResource = "resource"
	PointSecret   = "secret"
	PointProxy    = "proxy"
	// PointCommand is the point of a plugin's commands in [pluginv1.InvokeRequest].
	PointCommand = "command"
)

// Engine runs units; see localspace's Engine contract. Plugins do not implement Exec and RunOnce.
type Engine interface {
	Runs() []RunKind
	Endpoint(ctx context.Context) (string, error)
	HostAlias() string
	Start(ctx context.Context, u Unit) (Handle, error)
	Status(ctx context.Context, u Unit, h Handle) (string, error)
	Stop(ctx context.Context, u Unit, h Handle) error
	Remove(ctx context.Context, u Unit, h Handle) error
	Logs(ctx context.Context, u Unit, h Handle, follow bool, w io.Writer) error
	EnsureVolume(ctx context.Context, endpoint, owner, name string) (bool, error)
	RemoveVolume(ctx context.Context, endpoint, owner, name string) error
	RemoveOwner(ctx context.Context, endpoint, owner string) error
}

// Secret resolves ${secret:path}.
type Secret interface {
	Resolve(ctx context.Context, path string) (string, error)
	Set(ctx context.Context, path, value string) error
	List(ctx context.Context) ([]string, error)
}

// Proxy serves localspace's routes on the ports localspace chooses.
type Proxy interface {
	Apply(ctx context.Context, routes []Route, ports ProxyPorts) error
	URL(host string, tls bool, ports ProxyPorts) string
	Upstream(loopback string, hostPort int) Address
	Status(ctx context.Context) (ProxyStatus, error)
	TrustCA(ctx context.Context) (CATrust, error)
}

// Resource provides one kind of resource.
type Resource interface {
	Isolations() []Isolation
	DefaultPort() int
	Instance(r ResourceSpec, home string) (*Unit, error)
	SharedServer(version int) (*Unit, error)
	Provide(ctx context.Context, r ResourceSpec, p Provision) (map[string]string, error)
	References(r ResourceSpec, details map[string]string, a Address) map[string]string
	Drop(ctx context.Context, r ResourceSpec, p Provision, details map[string]string) error
}

// Command is a command a plugin adds to lo. It gets the arguments after its name and writes to stdout; stdin is
// not forwarded.
type Command struct {
	Short string
	Run   func(ctx context.Context, args []string, stdout io.Writer) error
}

// Plugin is everything a plugin provides, by name.
type Plugin struct {
	Engines   map[string]Engine
	Resources map[string]Resource
	Secrets   map[string]Secret
	Proxies   map[string]Proxy
	Commands  map[string]Command
}

// Handshake is what localspace and a plugin check before talking: the magic cookie keeps a plugin from running on
// its own, and the protocol version must match.
func Handshake() plugin.HandshakeConfig {
	return plugin.HandshakeConfig{
		ProtocolVersion: ProtocolVersion, MagicCookieKey: "LOCALSPACE_PLUGIN", MagicCookieValue: "v1",
	}
}

// PluginName is the name the protocol's service is dispensed under.
const PluginName = "localspace"

// GRPCPlugin connects go-plugin to the protocol's gRPC service, on both sides.
type GRPCPlugin struct {
	plugin.NetRPCUnsupportedPlugin

	// Impl is the plugin side's server; nil on localspace's side.
	Impl pluginv1.PluginServer
}

// GRPCServer implements [plugin.GRPCPlugin].
func (p *GRPCPlugin) GRPCServer(_ *plugin.GRPCBroker, s *grpc.Server) error {
	pluginv1.RegisterPluginServer(s, p.Impl)

	return nil
}

// GRPCClient implements [plugin.GRPCPlugin].
func (p *GRPCPlugin) GRPCClient(_ context.Context, _ *plugin.GRPCBroker, c *grpc.ClientConn) (any, error) {
	return pluginv1.NewPluginClient(c), nil
}

// Serve runs p as a plugin; it returns when localspace is done with it.
func Serve(p Plugin) {
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: Handshake(),
		Plugins:         plugin.PluginSet{PluginName: &GRPCPlugin{Impl: &server{p: p}}},
		GRPCServer:      plugin.DefaultGRPCServer,
	})
}

type server struct {
	pluginv1.UnimplementedPluginServer

	p Plugin
}

func (s *server) Describe(context.Context, *pluginv1.DescribeRequest) (*pluginv1.Description, error) {
	d := &pluginv1.Description{}

	add := func(point string, names []string) {
		for _, n := range names {
			d.Provides = append(d.Provides, &pluginv1.Provided{Point: point, Name: n})
		}
	}

	add(PointEngine, slices.Sorted(maps.Keys(s.p.Engines)))
	add(PointResource, slices.Sorted(maps.Keys(s.p.Resources)))
	add(PointSecret, slices.Sorted(maps.Keys(s.p.Secrets)))
	add(PointProxy, slices.Sorted(maps.Keys(s.p.Proxies)))

	for _, name := range slices.Sorted(maps.Keys(s.p.Commands)) {
		d.Commands = append(d.Commands, &pluginv1.CommandSpec{Use: name, Short: s.p.Commands[name].Short})
	}

	return d, nil
}

func (s *server) Invoke(ctx context.Context, req *pluginv1.InvokeRequest) (*pluginv1.InvokeResponse, error) {
	var a Args

	var err error
	if len(req.GetPayload()) > 0 {
		err = json.Unmarshal(req.GetPayload(), &a)
	}

	var result any
	if err == nil {
		result, err = s.dispatch(ctx, req.GetPoint(), req.GetName(), req.GetMethod(), a)
	}
	if err != nil {
		return failed(err), nil
	}

	payload, err := json.Marshal(result)
	if err != nil {
		return failed(err), nil
	}

	return &pluginv1.InvokeResponse{Payload: payload}, nil
}

func failed(err error) *pluginv1.InvokeResponse {
	resp := &pluginv1.InvokeResponse{ErrorMessage: err.Error()}

	if e, ok := errors.AsType[*Error](err); ok {
		resp.ErrorCode = string(e.Code)
	}

	return resp
}

func unknown(point, name, method string) error {
	return &Error{Code: NotFound, Message: fmt.Sprintf("no %s %s method %s", point, name, method)}
}

func (s *server) dispatch(ctx context.Context, point, name, method string, a Args) (any, error) {
	switch point {
	case PointEngine:
		if e, ok := s.p.Engines[name]; ok {
			return engineCall(ctx, e, method, a)
		}
	case PointResource:
		if r, ok := s.p.Resources[name]; ok {
			return resourceCall(ctx, r, method, a)
		}
	case PointSecret:
		if sec, ok := s.p.Secrets[name]; ok {
			return secretCall(ctx, sec, method, a)
		}
	case PointProxy:
		if p, ok := s.p.Proxies[name]; ok {
			return proxyCall(ctx, p, method, a)
		}
	}

	return nil, unknown(point, name, method)
}

func unit(a Args) Unit {
	if a.Unit == nil {
		return Unit{}
	}

	return *a.Unit
}

func engineCall(ctx context.Context, e Engine, method string, a Args) (any, error) {
	switch method {
	case "Runs":
		return e.Runs(), nil
	case "Endpoint":
		return e.Endpoint(ctx)
	case "HostAlias":
		return e.HostAlias(), nil
	case "Start":
		return e.Start(ctx, unit(a))
	case "Status":
		return e.Status(ctx, unit(a), a.Handle)
	case "Stop":
		return nil, e.Stop(ctx, unit(a), a.Handle)
	case "Remove":
		return nil, e.Remove(ctx, unit(a), a.Handle)
	case "EnsureVolume":
		return e.EnsureVolume(ctx, a.Endpoint, a.Owner, a.Name)
	case "RemoveVolume":
		return nil, e.RemoveVolume(ctx, a.Endpoint, a.Owner, a.Name)
	case "RemoveOwner":
		return nil, e.RemoveOwner(ctx, a.Endpoint, a.Owner)
	default:
		return nil, unknown(PointEngine, "", method)
	}
}

func spec(a Args) ResourceSpec {
	if a.Spec == nil {
		return ResourceSpec{}
	}

	return *a.Spec
}

func provision(a Args) Provision {
	if a.Provision == nil {
		return Provision{}
	}

	return *a.Provision
}

func resourceCall(ctx context.Context, r Resource, method string, a Args) (any, error) {
	switch method {
	case "Isolations":
		return r.Isolations(), nil
	case "DefaultPort":
		return r.DefaultPort(), nil
	case "Instance":
		return r.Instance(spec(a), a.Home)
	case "SharedServer":
		return r.SharedServer(a.Version)
	case "Provide":
		return r.Provide(ctx, spec(a), provision(a))
	case "References":
		var addr Address
		if a.Address != nil {
			addr = *a.Address
		}

		return r.References(spec(a), a.Details, addr), nil
	case "Drop":
		return nil, r.Drop(ctx, spec(a), provision(a), a.Details)
	default:
		return nil, unknown(PointResource, "", method)
	}
}

func secretCall(ctx context.Context, s Secret, method string, a Args) (any, error) {
	switch method {
	case "Resolve":
		return s.Resolve(ctx, a.Path)
	case "Set":
		return nil, s.Set(ctx, a.Path, a.Value)
	case "List":
		return s.List(ctx)
	default:
		return nil, unknown(PointSecret, "", method)
	}
}

func proxyCall(ctx context.Context, p Proxy, method string, a Args) (any, error) {
	switch method {
	case "Apply":
		return nil, p.Apply(ctx, a.Routes, a.Ports)
	case "URL":
		return p.URL(a.Host, a.TLS, a.Ports), nil
	case "Upstream":
		return p.Upstream(a.Loopback, a.HostPort), nil
	case "Status":
		return p.Status(ctx)
	case "TrustCA":
		return p.TrustCA(ctx)
	default:
		return nil, unknown(PointProxy, "", method)
	}
}

// chunkWriter sends what is written as stream chunks.
type chunkWriter struct {
	stream grpc.ServerStreamingServer[pluginv1.Chunk]
}

func (w chunkWriter) Write(p []byte) (int, error) {
	if err := w.stream.Send(&pluginv1.Chunk{Data: slices.Clone(p)}); err != nil {
		return 0, fmt.Errorf("send output: %w", err)
	}

	return len(p), nil
}

func (s *server) Stream(req *pluginv1.InvokeRequest, stream grpc.ServerStreamingServer[pluginv1.Chunk]) error {
	var a Args
	if len(req.GetPayload()) > 0 {
		if err := json.Unmarshal(req.GetPayload(), &a); err != nil {
			return stream.Send(&pluginv1.Chunk{ErrorCode: string(Invalid), ErrorMessage: err.Error()})
		}
	}

	ctx, w := stream.Context(), chunkWriter{stream: stream}

	var err error

	switch {
	case req.GetPoint() == PointCommand && s.p.Commands[req.GetMethod()].Run != nil:
		err = s.p.Commands[req.GetMethod()].Run(ctx, a.CommandArgs, w)
	case req.GetPoint() == PointEngine && req.GetMethod() == "Logs" && s.p.Engines[req.GetName()] != nil:
		err = s.p.Engines[req.GetName()].Logs(ctx, unit(a), a.Handle, a.Follow, w)
	default:
		err = unknown(req.GetPoint(), req.GetName(), req.GetMethod())
	}

	if err != nil {
		resp := failed(err)

		return stream.Send(&pluginv1.Chunk{ErrorCode: resp.GetErrorCode(), ErrorMessage: resp.GetErrorMessage()})
	}

	return nil
}
