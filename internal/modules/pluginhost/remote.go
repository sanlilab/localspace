package pluginhost

import (
	"context"
	"encoding/json"
	"io"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/sdk"
)

// convert copies a contract value into its sdk mirror, or back: both have the same JSON.
func convert[T any](from any) T {
	var to T

	if b, err := json.Marshal(from); err == nil {
		_ = json.Unmarshal(b, &to)
	}

	return to
}

// convertPtr is [convert] for an optional argument, which sdk.Args holds by pointer.
func convertPtr[T any](from any) *T {
	to := convert[T](from)

	return &to
}

// remoteEngine is a plugin's engine.
type remoteEngine struct {
	p    *process
	name string
}

func (e *remoteEngine) call(ctx context.Context, method string, a sdk.Args, out any) error {
	return e.p.invoke(ctx, sdk.PointEngine, e.name, method, a, out)
}

// Shutdown stops the plugin's process after a command.
func (e *remoteEngine) Shutdown(ctx context.Context) error { return e.p.Shutdown(ctx) }

func (e *remoteEngine) Runs() []contract.RunKind {
	var runs []contract.RunKind
	_ = e.p.ask(sdk.PointEngine, e.name, "Runs", sdk.Args{}, &runs)

	return runs
}

func (e *remoteEngine) Endpoint(ctx context.Context) (string, error) {
	var endpoint string
	err := e.call(ctx, "Endpoint", sdk.Args{}, &endpoint)

	return endpoint, err
}

func (e *remoteEngine) HostAlias() string {
	var alias string
	_ = e.p.ask(sdk.PointEngine, e.name, "HostAlias", sdk.Args{}, &alias)

	return alias
}

func (e *remoteEngine) Start(ctx context.Context, u contract.Unit) (contract.Handle, error) {
	var h contract.Handle
	err := e.call(ctx, "Start", sdk.Args{Unit: convertPtr[sdk.Unit](u)}, &h)

	return h, err
}

func (e *remoteEngine) Status(ctx context.Context, u contract.Unit, h contract.Handle) (string, error) {
	var status string
	err := e.call(ctx, "Status", sdk.Args{Unit: convertPtr[sdk.Unit](u), Handle: sdk.Handle(h)}, &status)

	return status, err
}

func (e *remoteEngine) Stop(ctx context.Context, u contract.Unit, h contract.Handle) error {
	return e.call(ctx, "Stop", sdk.Args{Unit: convertPtr[sdk.Unit](u), Handle: sdk.Handle(h)}, nil)
}

func (e *remoteEngine) Remove(ctx context.Context, u contract.Unit, h contract.Handle) error {
	return e.call(ctx, "Remove", sdk.Args{Unit: convertPtr[sdk.Unit](u), Handle: sdk.Handle(h)}, nil)
}

func (e *remoteEngine) Logs(ctx context.Context, u contract.Unit, h contract.Handle, follow bool, w io.Writer) error {
	return e.p.stream(ctx, sdk.PointEngine, e.name, "Logs",
		sdk.Args{Unit: convertPtr[sdk.Unit](u), Handle: sdk.Handle(h), Follow: follow}, w)
}

func (e *remoteEngine) Exec(
	ctx context.Context,
	u contract.Unit,
	h contract.Handle,
	argv []string,
	stdio contract.Stdio,
) (int, error) {
	return e.p.exec(ctx, e.name, sdk.Args{Unit: convertPtr[sdk.Unit](u), Handle: sdk.Handle(h), Argv: argv}, stdio)
}

// Stats implements [contract.Stater]. A plugin's engine that does not measure answers unavailable, which leaves its
// units without usage.
func (e *remoteEngine) Stats(
	ctx context.Context,
	endpoint string,
	handles []contract.Handle,
) (map[int]contract.Stats, error) {
	hs := lo.Map(handles, func(h contract.Handle, _ int) sdk.Handle { return sdk.Handle(h) })

	var out map[int]contract.Stats
	err := e.call(ctx, "Stats", sdk.Args{Endpoint: endpoint, Handles: hs}, &out)

	return out, err
}

// Capacity implements [contract.Stater].
func (e *remoteEngine) Capacity(ctx context.Context, endpoint string) (contract.Capacity, error) {
	var out contract.Capacity
	err := e.call(ctx, "Capacity", sdk.Args{Endpoint: endpoint}, &out)

	return out, err
}

// Limits implements [contract.Limiter]. A plugin's engine that does not tell holds units to none of their limits.
func (e *remoteEngine) Limits(kind contract.RunKind) contract.LimitSupport {
	var out contract.LimitSupport
	if err := e.p.ask(sdk.PointEngine, e.name, "Limits", sdk.Args{Run: sdk.RunKind(kind)}, &out); err != nil {
		return contract.LimitSupport{Memory: contract.LimitNone, CPU: contract.LimitNone}
	}

	return out
}

func (e *remoteEngine) RunOnce(context.Context, contract.Unit, []string, io.Reader) (string, error) {
	return "", contract.Errorf(contract.Unavailable, "engine %s is a plugin, which cannot run one-off containers",
		e.name)
}

func (e *remoteEngine) EnsureVolume(ctx context.Context, endpoint, owner, name string) (bool, error) {
	var created bool
	err := e.call(ctx, "EnsureVolume", sdk.Args{Endpoint: endpoint, Owner: owner, Name: name}, &created)

	return created, err
}

func (e *remoteEngine) RemoveVolume(ctx context.Context, endpoint, owner, name string) error {
	return e.call(ctx, "RemoveVolume", sdk.Args{Endpoint: endpoint, Owner: owner, Name: name}, nil)
}

func (e *remoteEngine) RemoveOwner(ctx context.Context, endpoint, owner string) error {
	return e.call(ctx, "RemoveOwner", sdk.Args{Endpoint: endpoint, Owner: owner}, nil)
}

// remoteSecret is a plugin's secret store.
type remoteSecret struct {
	p    *process
	name string
}

// Shutdown stops the plugin's process after a command.
func (s *remoteSecret) Shutdown(ctx context.Context) error { return s.p.Shutdown(ctx) }

func (s *remoteSecret) Resolve(ctx context.Context, path string) (string, error) {
	var v string
	err := s.p.invoke(ctx, sdk.PointSecret, s.name, "Resolve", sdk.Args{Path: path}, &v)

	return v, err
}

func (s *remoteSecret) Set(ctx context.Context, path, value string) error {
	return s.p.invoke(ctx, sdk.PointSecret, s.name, "Set", sdk.Args{Path: path, Value: value}, nil)
}

func (s *remoteSecret) List(ctx context.Context) ([]string, error) {
	var paths []string
	err := s.p.invoke(ctx, sdk.PointSecret, s.name, "List", sdk.Args{}, &paths)

	return paths, err
}

// remoteProxy is a plugin's proxy.
type remoteProxy struct {
	p    *process
	name string
}

// Shutdown stops the plugin's process after a command.
func (x *remoteProxy) Shutdown(ctx context.Context) error { return x.p.Shutdown(ctx) }

func (x *remoteProxy) Apply(ctx context.Context, routes []contract.Route, ports contract.ProxyPorts) error {
	return x.p.invoke(ctx, sdk.PointProxy, x.name, "Apply",
		sdk.Args{Routes: convert[[]sdk.Route](routes), Ports: convert[sdk.ProxyPorts](ports)}, nil)
}

func (x *remoteProxy) URL(host string, tls bool, ports contract.ProxyPorts) string {
	var url string
	_ = x.p.ask(sdk.PointProxy, x.name, "URL",
		sdk.Args{Host: host, TLS: tls, Ports: convert[sdk.ProxyPorts](ports)}, &url)

	return url
}

func (x *remoteProxy) Status(ctx context.Context) (contract.ProxyStatus, error) {
	var s contract.ProxyStatus
	err := x.p.invoke(ctx, sdk.PointProxy, x.name, "Status", sdk.Args{}, &s)

	return s, err
}

func (x *remoteProxy) Upstream(loopback string, hostPort int) contract.Address {
	var a contract.Address
	_ = x.p.ask(sdk.PointProxy, x.name, "Upstream",
		sdk.Args{Loopback: loopback, HostPort: hostPort}, &a)

	return a
}

func (x *remoteProxy) TrustCA(ctx context.Context) (contract.CATrust, error) {
	var t contract.CATrust
	err := x.p.invoke(ctx, sdk.PointProxy, x.name, "TrustCA", sdk.Args{}, &t)

	return t, err
}

// remoteResource is a plugin's resource kind.
type remoteResource struct {
	p    *process
	name string
}

// Shutdown stops the plugin's process after a command.
func (r *remoteResource) Shutdown(ctx context.Context) error { return r.p.Shutdown(ctx) }

func (r *remoteResource) call(ctx context.Context, method string, a sdk.Args, out any) error {
	return r.p.invoke(ctx, sdk.PointResource, r.name, method, a, out)
}

func provisionArg(p contract.Provision) *sdk.Provision {
	return &sdk.Provision{
		Endpoint: p.Endpoint, Server: convert[sdk.Server](p.Server), Unit: convert[sdk.Unit](p.Unit),
		Handle: sdk.Handle(p.Handle),
	}
}

func (r *remoteResource) Isolations() []contract.Isolation {
	var out []contract.Isolation
	_ = r.p.ask(sdk.PointResource, r.name, "Isolations", sdk.Args{}, &out)

	return out
}

func (r *remoteResource) DefaultPort() int {
	var p int
	_ = r.p.ask(sdk.PointResource, r.name, "DefaultPort", sdk.Args{}, &p)

	return p
}

func (r *remoteResource) Instance(s contract.ResourceSpec, home string) (*contract.Unit, error) {
	var u *contract.Unit
	err := r.p.ask(
		sdk.PointResource,
		r.name,
		"Instance",
		sdk.Args{Spec: convertPtr[sdk.ResourceSpec](s), Home: home},
		&u,
	)

	return u, err
}

func (r *remoteResource) SharedServer(version int) (*contract.Unit, error) {
	var u *contract.Unit
	err := r.p.ask(sdk.PointResource, r.name, "SharedServer", sdk.Args{Version: version}, &u)

	return u, err
}

func (r *remoteResource) Provide(
	ctx context.Context,
	s contract.ResourceSpec,
	p contract.Provision,
) (map[string]string, error) {
	var d map[string]string
	err := r.call(ctx, "Provide", sdk.Args{Spec: convertPtr[sdk.ResourceSpec](s), Provision: provisionArg(p)}, &d)

	return d, err
}

func (r *remoteResource) Attributes() []string {
	var out []string
	_ = r.p.ask(sdk.PointResource, r.name, "Attributes", sdk.Args{}, &out)

	return out
}

func (r *remoteResource) References(
	s contract.ResourceSpec,
	d map[string]string,
	a contract.Address,
) map[string]string {
	var refs map[string]string
	_ = r.p.ask(sdk.PointResource, r.name, "References", sdk.Args{
		Spec: convertPtr[sdk.ResourceSpec](s), Details: d, Address: convertPtr[sdk.Address](a),
	}, &refs)

	return refs
}

func (r *remoteResource) Drop(
	ctx context.Context,
	s contract.ResourceSpec,
	p contract.Provision,
	d map[string]string,
) error {
	return r.call(
		ctx,
		"Drop",
		sdk.Args{Spec: convertPtr[sdk.ResourceSpec](s), Provision: provisionArg(p), Details: d},
		nil,
	)
}

// remoteTool is a plugin's MCP tool.
type remoteTool struct {
	p    *process
	spec contract.ToolSpec
}

// Shutdown stops the plugin's process after a command.
func (t *remoteTool) Shutdown(ctx context.Context) error { return t.p.Shutdown(ctx) }

// Spec implements [contract.Tool] from the plugin's description, without starting it.
func (t *remoteTool) Spec() contract.ToolSpec { return t.spec }

// Call implements [contract.Tool]. The plugin protocol carries a tool's result, not its progress.
func (t *remoteTool) Call(
	ctx context.Context,
	input json.RawMessage,
	_ contract.ToolProgress,
) (json.RawMessage, error) {
	var out json.RawMessage
	err := t.p.invoke(ctx, sdk.PointTool, t.spec.Name, "Call", sdk.Args{Input: input}, &out)

	return out, err
}
