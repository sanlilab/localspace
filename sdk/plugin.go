package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"sync"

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
	// PointTool is the point of a plugin's MCP tools in [pluginv1.InvokeRequest]; the method is "Call".
	PointTool = "tool"
)

// Engine runs units; see localspace's Engine contract. Plugins do not implement RunOnce.
type Engine interface {
	Runs() []RunKind
	Endpoint(ctx context.Context) (string, error)
	HostAlias() string
	Start(ctx context.Context, u Unit) (Handle, error)
	Status(ctx context.Context, u Unit, h Handle) (string, error)
	Stop(ctx context.Context, u Unit, h Handle) error
	Remove(ctx context.Context, u Unit, h Handle) error
	Logs(ctx context.Context, u Unit, h Handle, follow bool, w io.Writer) error
	// Exec runs argv in the unit and returns its exit code. Stdin is not a terminal. When ctx ends, as when an agent
	// gives up on a call, Exec must end argv and every process argv started before it returns; an engine that runs
	// argv on this machine gets that from [EndGroupOnCancel].
	Exec(ctx context.Context, u Unit, h Handle, argv []string, stdio Stdio) (int, error)
	EnsureVolume(ctx context.Context, endpoint, owner, name string) (bool, error)
	RemoveVolume(ctx context.Context, endpoint, owner, name string) error
	RemoveOwner(ctx context.Context, endpoint, owner string) error
}

// Stater is an engine that measures what its units use; see localspace's Stater contract. An engine that is not one
// shows no usage.
type Stater interface {
	// Stats measures the units of handles that run, keyed by their index in handles.
	Stats(ctx context.Context, endpoint string, handles []Handle) (map[int]Stats, error)
	// Capacity is what the engine's units at endpoint can use; zero when they share the host's.
	Capacity(ctx context.Context, endpoint string) (Capacity, error)
}

// Limiter is an engine that tells how it holds units to their limits; see localspace's Limiter contract. An engine
// that is not one holds them to none, and localspace warns that the limits have no effect.
type Limiter interface {
	Limits(run RunKind) LimitSupport
}

// Stdio connects a command an engine's Exec runs. In is an [*os.File], so a command can read it directly and an
// [exec.Cmd] does not wait for stdin to end once the command exits.
type Stdio struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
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
	// Attributes are what templates' references may read from the kind (${db.url}); References returns them.
	Attributes() []string
	References(r ResourceSpec, details map[string]string, a Address) map[string]string
	Drop(ctx context.Context, r ResourceSpec, p Provision, details map[string]string) error
}

// Command is a command a plugin adds to lo. It gets the arguments after its name and writes to stdout; stdin is
// not forwarded.
type Command struct {
	Short string
	Run   func(ctx context.Context, args []string, stdout io.Writer) error
}

// Tool is a tool a plugin adds to lo's MCP server (`lo mcp`), which coding agents call. Its name, the key in
// [Plugin.Tools], must match [a-zA-Z0-9_-]{1,64} and no other tool's.
type Tool struct {
	// Description tells the agent what the tool does and when to call it.
	Description string
	// InputSchema is the JSON Schema (draft 2020-12) of the arguments object, such as
	// {"type": "object", "properties": {"workspace": {"type": "string"}}, "required": ["workspace"]}; its type must
	// be "object", or localspace refuses the plugin. Nil takes any object. lo does not validate the arguments
	// against it: Run must.
	InputSchema map[string]any
	// Effect is what the tool does to the machine: [ToolReads], [ToolChanges] or [ToolDestroys]. Agents' clients
	// run a reading tool without asking and ask before one that destroys. Empty means it may change and destroy
	// anything.
	Effect ToolEffect
	// Run gets the arguments as a JSON object and returns the result, which the agent reads as JSON. An [*Error]
	// reaches the agent as the tool's error, with its code.
	Run func(ctx context.Context, input json.RawMessage) (any, error)
}

// ToolEffect is what a [Tool] does to the machine.
type ToolEffect string

// Tool effects.
const (
	// ToolReads changes nothing: it lists, reads and measures.
	ToolReads ToolEffect = "read"
	// ToolChanges changes state but loses no data: it starts, stops or creates.
	ToolChanges ToolEffect = "change"
	// ToolDestroys may lose data: it removes or re-creates.
	ToolDestroys ToolEffect = "destroy"
)

// Plugin is everything a plugin provides, by name.
type Plugin struct {
	Engines   map[string]Engine
	Resources map[string]Resource
	Secrets   map[string]Secret
	Proxies   map[string]Proxy
	Commands  map[string]Command
	Tools     map[string]Tool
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

	for _, name := range slices.Sorted(maps.Keys(s.p.Tools)) {
		schema := s.p.Tools[name].InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object"}
		}

		b, err := json.Marshal(schema)
		if err != nil {
			return nil, fmt.Errorf("tool %s: input schema: %w", name, err)
		}

		d.Tools = append(d.Tools, &pluginv1.ToolSpec{
			Name: name, Description: s.p.Tools[name].Description, InputSchema: b,
			Effect: string(s.p.Tools[name].Effect),
		})
	}

	return d, nil
}

func (s *server) Invoke(ctx context.Context, req *pluginv1.InvokeRequest) (*pluginv1.InvokeResponse, error) {
	a, err := decodeArgs(req.GetPayload())
	if err != nil {
		return failed(err), nil
	}

	result, err := s.dispatch(ctx, req.GetPoint(), req.GetName(), req.GetMethod(), a)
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
	return Errorf(NotFound, "no %s %s method %s", point, name, method)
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
	case PointTool:
		if t, ok := s.p.Tools[name]; ok && method == "Call" && t.Run != nil {
			return toolCall(ctx, t, a)
		}
	}

	return nil, unknown(point, name, method)
}

// deref is what p points to, or the zero value of an argument the caller left out.
func deref[T any](p *T) T {
	if p == nil {
		var zero T

		return zero
	}

	return *p
}

// decodeArgs reads a call's arguments from its payload; an empty payload carries none.
func decodeArgs(payload []byte) (Args, error) {
	var a Args
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &a); err != nil {
			return Args{}, &Error{Code: Invalid, Message: err.Error()}
		}
	}

	return a, nil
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
		return e.Start(ctx, deref(a.Unit))
	case "Status":
		return e.Status(ctx, deref(a.Unit), a.Handle)
	case "Stop":
		return nil, e.Stop(ctx, deref(a.Unit), a.Handle)
	case "Remove":
		return nil, e.Remove(ctx, deref(a.Unit), a.Handle)
	case "EnsureVolume":
		return e.EnsureVolume(ctx, a.Endpoint, a.Owner, a.Name)
	case "RemoveVolume":
		return nil, e.RemoveVolume(ctx, a.Endpoint, a.Owner, a.Name)
	case "RemoveOwner":
		return nil, e.RemoveOwner(ctx, a.Endpoint, a.Owner)
	case "Stats", "Capacity":
		return staterCall(ctx, e, method, a)
	case "Limits":
		l, ok := e.(Limiter)
		if !ok {
			return nil, Errorf(Unavailable, "the engine does not tell its limits")
		}

		return l.Limits(a.Run), nil
	default:
		return nil, unknown(PointEngine, "", method)
	}
}

func staterCall(ctx context.Context, e Engine, method string, a Args) (any, error) {
	s, ok := e.(Stater)
	if !ok {
		return nil, Errorf(Unavailable, "the engine does not measure its units")
	}

	if method == "Stats" {
		return s.Stats(ctx, a.Endpoint, a.Handles)
	}

	return s.Capacity(ctx, a.Endpoint)
}

func resourceCall(ctx context.Context, r Resource, method string, a Args) (any, error) {
	switch method {
	case "Isolations":
		return r.Isolations(), nil
	case "DefaultPort":
		return r.DefaultPort(), nil
	case "Instance":
		return r.Instance(deref(a.Spec), a.Home)
	case "SharedServer":
		return r.SharedServer(a.Version)
	case "Provide":
		return r.Provide(ctx, deref(a.Spec), deref(a.Provision))
	case "Attributes":
		return r.Attributes(), nil
	case "References":
		return r.References(deref(a.Spec), a.Details, deref(a.Address)), nil
	case "Drop":
		return nil, r.Drop(ctx, deref(a.Spec), deref(a.Provision), a.Details)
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

// toolCall runs a tool; arguments omitted by the agent arrive as an empty object.
func toolCall(ctx context.Context, t Tool, a Args) (any, error) {
	input := a.Input
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}

	return t.Run(ctx, input)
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
	a, err := decodeArgs(req.GetPayload())
	if err != nil {
		return sendFailure(stream, err)
	}

	ctx, w := stream.Context(), chunkWriter{stream: stream}

	switch {
	case req.GetPoint() == PointCommand && s.p.Commands[req.GetMethod()].Run != nil:
		err = s.p.Commands[req.GetMethod()].Run(ctx, a.CommandArgs, w)
	case req.GetPoint() == PointEngine && req.GetMethod() == "Logs" && s.p.Engines[req.GetName()] != nil:
		err = s.p.Engines[req.GetName()].Logs(ctx, deref(a.Unit), a.Handle, a.Follow, w)
	default:
		err = unknown(req.GetPoint(), req.GetName(), req.GetMethod())
	}

	if err != nil {
		return sendFailure(stream, err)
	}

	return nil
}

// sendFailure ends a stream with err as its last chunk.
func sendFailure(stream grpc.ServerStreamingServer[pluginv1.Chunk], err error) error {
	resp := failed(err)

	return stream.Send(&pluginv1.Chunk{ErrorCode: resp.GetErrorCode(), ErrorMessage: resp.GetErrorMessage()})
}

// Exec runs an engine's Exec with the stream as its stdio.
func (s *server) Exec(stream grpc.BidiStreamingServer[pluginv1.ExecInput, pluginv1.ExecOutput]) error {
	first, err := stream.Recv()
	if err != nil {
		return fmt.Errorf("receive the call: %w", err)
	}

	out := &execOutput{stream: stream}
	call := first.GetCall()

	e := s.p.Engines[call.GetName()]
	if call.GetPoint() != PointEngine || call.GetMethod() != "Exec" || e == nil {
		return out.done(0, unknown(call.GetPoint(), call.GetName(), call.GetMethod()))
	}

	a, err := decodeArgs(call.GetPayload())
	if err != nil {
		return out.done(0, err)
	}

	// An OS pipe rather than an io.Pipe: see [Stdio].
	stdin, feed, err := os.Pipe()
	if err != nil {
		return out.done(0, fmt.Errorf("create stdin: %w", err))
	}

	// Closing stdin also ends feedStdin when it waits to write what the command never reads.
	defer func() { _ = stdin.Close() }()

	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()

	go feedStdin(stream, feed, cancel)

	code, err := e.Exec(ctx, deref(a.Unit), a.Handle, a.Argv, Stdio{
		In: stdin, Out: execWriter{o: out}, Err: execWriter{o: out, stderr: true},
	})

	return out.done(code, err)
}

// feedStdin writes the stdin the stream carries to feed and closes feed when stdin ends; it keeps reading after
// that, until the stream ends, for a cancel, on which it calls cancel.
func feedStdin(
	stream grpc.BidiStreamingServer[pluginv1.ExecInput, pluginv1.ExecOutput],
	feed *os.File,
	cancel context.CancelFunc,
) {
	open := true

	defer func() {
		if open {
			_ = feed.Close()
		}
	}()

	for {
		in, err := stream.Recv()

		switch {
		case err != nil:
			return
		case in.GetCancel():
			cancel()

			return
		case !open:
		case in.GetStdinClosed():
			_ = feed.Close()
			open = false
		default:
			if _, err = feed.Write(in.GetStdin()); err != nil {
				_ = feed.Close()
				open = false
			}
		}
	}
}

// execOutput sends a command's output; an engine may write stdout and stderr from two goroutines.
type execOutput struct {
	mu     sync.Mutex
	stream grpc.BidiStreamingServer[pluginv1.ExecInput, pluginv1.ExecOutput]
}

func (o *execOutput) send(m *pluginv1.ExecOutput) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	if err := o.stream.Send(m); err != nil {
		return fmt.Errorf("send output: %w", err)
	}

	return nil
}

// done sends the command's exit code, or the error that kept it from running.
func (o *execOutput) done(code int, err error) error {
	m := &pluginv1.ExecOutput{Done: true, ExitCode: int32(code)} //nolint:gosec // G115: exit codes fit in int32.
	if err != nil {
		resp := failed(err)
		m.ErrorCode, m.ErrorMessage = resp.GetErrorCode(), resp.GetErrorMessage()
	}

	return o.send(m)
}

// execWriter sends what is written as the command's stdout or stderr.
type execWriter struct {
	o      *execOutput
	stderr bool
}

func (w execWriter) Write(p []byte) (int, error) {
	m := &pluginv1.ExecOutput{Stdout: slices.Clone(p)}
	if w.stderr {
		m = &pluginv1.ExecOutput{Stderr: slices.Clone(p)}
	}

	if err := w.o.send(m); err != nil {
		return 0, err
	}

	return len(p), nil
}
