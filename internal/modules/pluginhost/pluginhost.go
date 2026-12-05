// Package pluginhost runs localspace's plugins: executables lo-plugin-* in ~/.localspace/plugins that provide
// engines, resources, secret stores and proxies, and add commands, over the gRPC protocol of the sdk module. A
// plugin's process starts when a command first needs it and stops when the command ends.
package pluginhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/go-plugin"
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/release"
	"github.com/sanlilab/localspace/sdk"
	"github.com/sanlilab/localspace/sdk/pluginv1"
)

// ServiceName is the module's name.
const ServiceName = contract.PluginsService

const (
	filePrefix    = release.PluginPrefix
	cacheFile     = ".describe-cache.json"
	startTimeout  = 10 * time.Second
	cacheFileMode = 0o600
	// busyTries and busyWait bound how long a start waits out ETXTBSY; see [process.start].
	busyTries = 10
	busyWait  = 50 * time.Millisecond
)

// Module plugs the plugins into the kernel. It is registered after the built-in modules, so that a plugin claiming
// a built-in's name is refused.
type Module struct {
	// Dir holds the plugins; empty means ~/.localspace/plugins.
	Dir string
	// Env is added to every plugin process's environment.
	Env []string
	// Releases is the GitHub API of the repository whose releases carry named plugins; empty means
	// [DefaultReleases].
	Releases string
}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register reads every plugin's description, launching a plugin only when it changed since the last time, and
// provides what the plugins declare. Unlike other modules it does I/O while registering: commands must exist
// before the command line is parsed.
func (m Module) Register(r *kernel.Registrar) error {
	dir := m.Dir
	if dir == "" {
		home, err := config.Home()
		if err != nil {
			return err
		}

		dir = filepath.Join(home, "plugins")
	}

	plugins, err := discover(dir, m.Env)
	if err != nil {
		return err
	}

	claimed, builtins := map[string]string{}, map[string]bool{}
	for _, s := range r.Injector().ListProvidedServices() {
		claimed[s.Service], builtins[s.Service] = "a built-in module", true
	}

	for _, p := range plugins {
		if err = p.provide(r, claimed); err != nil {
			return err
		}
	}

	releases := m.Releases
	if releases == "" {
		releases = DefaultReleases
	}

	h := &host{
		dir: dir, env: m.Env, releases: releases, injector: r.Injector(), builtins: builtins, plugins: plugins,
	}
	do.ProvideNamedValue[contract.Plugins](r.Injector(), ServiceName, h)
	r.Command(h.pluginCommand())

	return nil
}

// description is what a plugin said it provides, cached by the file's size and modification time. Each tool is
// also in Provides, as tool.<name>, so that names collide as providers' do.
type description struct {
	ModTime  time.Time     `json:"modTime"`
	Size     int64         `json:"size"`
	Provides []provided    `json:"provides"`
	Commands []commandSpec `json:"commands"`
	Tools    []toolSpec    `json:"tools,omitempty"`
}

type commandSpec struct {
	Use   string `json:"use"`
	Short string `json:"short"`
}

type provided struct {
	Point string `json:"point"`
	Name  string `json:"name"`
}

// service is the name the injector knows what pr provides by.
func (pr provided) service() string { return pr.Point + "." + pr.Name }

type toolSpec struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	InputSchema json.RawMessage     `json:"inputSchema"`
	Effect      contract.ToolEffect `json:"effect,omitempty"`
}

// toolName is what MCP clients and the models behind them accept as a tool's name.
var toolName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// discover lists the plugins in dir with their descriptions.
func discover(dir string, env []string) ([]*process, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read plugins in %s: %w", dir, err)
	}

	cache := map[string]description{}
	if b, readErr := os.ReadFile(filepath.Join(dir, cacheFile)); readErr == nil {
		_ = json.Unmarshal(b, &cache)
	}

	var plugins []*process

	changed := false

	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), filePrefix) {
			continue
		}

		info, infoErr := e.Info()
		if infoErr != nil {
			return nil, fmt.Errorf("read plugin %s: %w", e.Name(), infoErr)
		}

		p := &process{path: filepath.Join(dir, e.Name()), name: strings.TrimPrefix(e.Name(), filePrefix), env: env}

		d, cached := cache[p.path]
		if !cached || !d.ModTime.Equal(info.ModTime()) || d.Size != info.Size() {
			if d, err = p.describe(); err != nil {
				return nil, err
			}

			d.ModTime, d.Size = info.ModTime(), info.Size()
			cache[p.path], changed = d, true
		}

		p.desc = d
		plugins = append(plugins, p)
	}

	if changed {
		if b, encErr := json.Marshal(cache); encErr == nil {
			_ = os.WriteFile(filepath.Join(dir, cacheFile), b, cacheFileMode)
		}
	}

	return plugins, nil
}

// process is one plugin executable and, once a command needed it, its running process.
type process struct {
	path string
	name string
	env  []string
	desc description
	// bound is set once the plugin provides its providers: a plugin that collides is listed but provides nothing.
	bound bool

	mu     sync.Mutex
	client *plugin.Client
	rpc    pluginv1.PluginClient
}

// start starts the plugin's process once and returns its client. On Linux, executing a binary this process has just
// written fails with ETXTBSY while a child forked at the same moment still holds the written file open, until that
// child execs (golang/go#22315): an install while lo runs hits it, so start tries again for a moment.
func (p *process) start() (pluginv1.PluginClient, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.rpc != nil {
		return p.rpc, nil
	}

	for try := 1; ; try++ {
		client, pc, err := p.connect()
		if err == nil {
			p.client, p.rpc = client, pc

			return pc, nil
		}

		if !errors.Is(err, syscall.ETXTBSY) || try == busyTries {
			return nil, err
		}

		time.Sleep(busyWait)
	}
}

// connect starts the plugin's process and dispenses its client.
func (p *process) connect() (*plugin.Client, pluginv1.PluginClient, error) {
	cmd := exec.Command(p.path) //nolint:gosec,noctx // G204: installing a plugin is trusting it; it outlives ctx.
	cmd.Env = append(os.Environ(), p.env...)

	client := plugin.NewClient(&plugin.ClientConfig{
		HandshakeConfig:  sdk.Handshake(),
		Plugins:          plugin.PluginSet{sdk.PluginName: &sdk.GRPCPlugin{}},
		Cmd:              cmd,
		AllowedProtocols: []plugin.Protocol{plugin.ProtocolGRPC},
		StartTimeout:     startTimeout,
		Logger:           hclog.NewNullLogger(),
	})

	rpc, err := client.Client()
	if err != nil {
		client.Kill()

		return nil, nil, p.unavailable(err)
	}

	raw, err := rpc.Dispense(sdk.PluginName)
	if err != nil {
		client.Kill()

		return nil, nil, p.unavailable(err)
	}

	pc, ok := raw.(pluginv1.PluginClient)
	if !ok {
		client.Kill()

		return nil, nil, contract.Errorf(contract.Unavailable, "plugin %s speaks another protocol", p.name)
	}

	return client, pc, nil
}

// Shutdown stops the plugin's process; the kernel's injector calls it through every service the plugin backs.
func (p *process) Shutdown(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.client != nil {
		p.client.Kill()
		p.client, p.rpc = nil, nil
	}

	return nil
}

func (p *process) describe() (description, error) {
	rpc, err := p.start()
	if err != nil {
		return description{}, err
	}

	defer func() { _ = p.Shutdown(context.Background()) }()

	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()

	resp, err := rpc.Describe(ctx, &pluginv1.DescribeRequest{})
	if err != nil {
		return description{}, p.unavailable(fmt.Errorf("describe: %w", err))
	}

	var d description

	for _, pr := range resp.GetProvides() {
		d.Provides = append(d.Provides, provided{Point: pr.GetPoint(), Name: pr.GetName()})
	}

	for _, c := range resp.GetCommands() {
		d.Commands = append(d.Commands, commandSpec{Use: c.GetUse(), Short: c.GetShort()})
	}

	for _, t := range resp.GetTools() {
		if !toolName.MatchString(t.GetName()) {
			return description{}, contract.Errorf(contract.Invalid,
				"plugin %s: tool name %q is not 1 to 64 letters, digits, _ or -", p.name, t.GetName())
		}

		if !objectSchema(t.GetInputSchema()) {
			return description{}, contract.Errorf(contract.Invalid,
				`plugin %s: tool %s's input schema is not a JSON Schema object of "type": "object"`, p.name,
				t.GetName())
		}

		switch effect := contract.ToolEffect(t.GetEffect()); effect {
		case "", contract.ToolReads, contract.ToolChanges, contract.ToolDestroys:
		default:
			return description{}, contract.Errorf(contract.Invalid,
				"plugin %s: tool %s has effect %q, not read, change or destroy", p.name, t.GetName(), effect)
		}

		d.Provides = append(d.Provides, provided{Point: sdk.PointTool, Name: t.GetName()})
		d.Tools = append(d.Tools, toolSpec{
			Name: t.GetName(), Description: t.GetDescription(), InputSchema: t.GetInputSchema(),
			Effect: contract.ToolEffect(t.GetEffect()),
		})
	}

	return d, nil
}

// objectSchema says whether b is a JSON Schema for an arguments object, the only input an MCP tool may take; the
// MCP server refuses to start with any other.
func objectSchema(b []byte) bool {
	var s map[string]any

	return json.Unmarshal(b, &s) == nil && s["type"] == "object"
}

// open starts the plugin and encodes the arguments of a call of method.
func (p *process) open(method string, args sdk.Args) (pluginv1.PluginClient, []byte, error) {
	rpc, err := p.start()
	if err != nil {
		return nil, nil, err
	}

	payload, err := json.Marshal(args)
	if err != nil {
		return nil, nil, fmt.Errorf("plugin %s: encode %s: %w", p.name, method, err)
	}

	return rpc, payload, nil
}

// unavailable is err as the plugin being unreachable.
func (p *process) unavailable(err error) error {
	return contract.Errorf(contract.Unavailable, "plugin %s: %w", p.name, err)
}

// invoke calls method of the provider point.name and decodes its result into out.
func (p *process) invoke(ctx context.Context, point, name, method string, args sdk.Args, out any) error {
	rpc, payload, err := p.open(method, args)
	if err != nil {
		return err
	}

	resp, err := rpc.Invoke(ctx, &pluginv1.InvokeRequest{Point: point, Name: name, Method: method, Payload: payload})
	if err != nil {
		return p.unavailable(err)
	}

	if err = remoteError(p.name, resp.GetErrorCode(), resp.GetErrorMessage()); err != nil {
		return err
	}

	if out == nil || len(resp.GetPayload()) == 0 {
		return nil
	}

	if err = json.Unmarshal(resp.GetPayload(), out); err != nil {
		return fmt.Errorf("plugin %s: decode %s: %w", p.name, method, err)
	}

	return nil
}

// stream calls a streaming method and copies its output to w.
func (p *process) stream(ctx context.Context, point, name, method string, args sdk.Args, w io.Writer) error {
	rpc, payload, err := p.open(method, args)
	if err != nil {
		return err
	}

	s, err := rpc.Stream(ctx, &pluginv1.InvokeRequest{Point: point, Name: name, Method: method, Payload: payload})
	if err != nil {
		return p.unavailable(err)
	}

	for {
		chunk, recvErr := s.Recv()
		if errors.Is(recvErr, io.EOF) {
			return nil
		}

		if recvErr != nil {
			return p.unavailable(recvErr)
		}

		if err = remoteError(p.name, chunk.GetErrorCode(), chunk.GetErrorMessage()); err != nil {
			return err
		}

		if _, err = w.Write(chunk.GetData()); err != nil {
			return fmt.Errorf("write output of %s: %w", p.name, err)
		}
	}
}

// execCancelGrace is how long a cancelled exec waits for the plugin to end the command and say so. A plugin that
// predates cancel is cut off then, which ends its call's context.
const execCancelGrace = 15 * time.Second

// exec runs the Exec of the engine called name: stdio.In becomes the command's stdin, its output goes to stdio.Out
// and stdio.Err. When ctx ends, the plugin is told to cancel over the stream, and exec returns once it has ended the
// command, as the Engine contract asks; dropping the stream would return while the plugin still kills it.
func (p *process) exec(ctx context.Context, name string, args sdk.Args, stdio contract.Stdio) (int, error) {
	rpc, payload, err := p.open("Exec", args)
	if err != nil {
		return 0, err
	}

	// The stream outlives ctx, to carry the cancel. Ending it also ends sendStdin when it still waits to send.
	streamCtx, end := context.WithCancel(context.WithoutCancel(ctx))
	defer end()

	s, err := rpc.Exec(streamCtx)
	if err == nil {
		call := &pluginv1.InvokeRequest{Point: sdk.PointEngine, Name: name, Method: "Exec", Payload: payload}
		err = s.Send(&pluginv1.ExecInput{Call: call})
	}

	if err != nil {
		return 0, p.unavailable(err)
	}

	send := &execSender{s: s}

	go sendStdin(send, stdio.In)
	go cancelWhenDone(ctx, streamCtx, send, end)

	return p.receive(s, stdio)
}

// cancelWhenDone tells the plugin to cancel once ctx ends, and ends the stream if the plugin has not finished within
// execCancelGrace.
func cancelWhenDone(ctx, stream context.Context, send *execSender, end context.CancelFunc) {
	select {
	case <-stream.Done():
		return
	case <-ctx.Done():
	}

	// Sending may wait behind stdin the plugin does not read; the grace runs meanwhile.
	go func() { _ = send.send(&pluginv1.ExecInput{Cancel: true}) }()

	grace := time.NewTimer(execCancelGrace)
	defer grace.Stop()

	select {
	case <-stream.Done():
	case <-grace.C:
		end()
	}
}

// receive copies the command's output until the plugin says it is done.
func (p *process) receive(s pluginv1.Plugin_ExecClient, stdio contract.Stdio) (int, error) {
	for {
		out, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return 0, contract.Errorf(contract.Unavailable, "plugin %s: exec ended without an exit code", p.name)
		}

		if err != nil {
			return 0, p.unavailable(err)
		}

		if out.GetDone() {
			return int(out.GetExitCode()), remoteError(p.name, out.GetErrorCode(), out.GetErrorMessage())
		}

		if err = writeOutput(stdio.Out, out.GetStdout()); err == nil {
			err = writeOutput(stdio.Err, out.GetStderr())
		}

		if err != nil {
			return 0, fmt.Errorf("write output of %s: %w", p.name, err)
		}
	}
}

// execSender sends on an exec stream one message at a time, for the goroutines that send stdin and the cancel.
type execSender struct {
	mu sync.Mutex
	s  pluginv1.Plugin_ExecClient
}

func (e *execSender) send(m *pluginv1.ExecInput) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.s.Send(m)
}

// sendStdin sends in as the command's stdin, then its end. A read that never returns, as from a terminal, outlives
// the command; the stream it sends on has ended by then.
func sendStdin(s *execSender, in io.Reader) {
	if in != nil {
		_, _ = io.Copy(stdinWriter{s: s}, in)
	}

	_ = s.send(&pluginv1.ExecInput{StdinClosed: true})
}

type stdinWriter struct {
	s *execSender
}

func (w stdinWriter) Write(b []byte) (int, error) {
	if err := w.s.send(&pluginv1.ExecInput{Stdin: b}); err != nil {
		return 0, fmt.Errorf("send stdin: %w", err)
	}

	return len(b), nil
}

func writeOutput(w io.Writer, b []byte) error {
	if w == nil || len(b) == 0 {
		return nil
	}

	_, err := w.Write(b)

	return err
}

func remoteError(plugin, code, message string) error {
	switch {
	case message == "":
		return nil
	case code != "":
		return contract.Errorf(contract.Code(code), "%s", message)
	default:
		return fmt.Errorf("plugin %s: %s", plugin, message)
	}
}

// provide declares the plugin's providers and commands, refusing a name something else already claimed.
func (p *process) provide(r *kernel.Registrar, claimed map[string]string) error {
	for _, pr := range p.desc.Provides {
		service := pr.service()
		if other, taken := claimed[service]; taken {
			return fmt.Errorf("%s is provided by both %s and plugin %s", service, other, p.path)
		}

		claimed[service] = "plugin " + p.path

		if err := bind(r.Injector(), p, pr); err != nil {
			return err
		}
	}

	for _, c := range p.desc.Commands {
		r.Command(&cobra.Command{
			Use: c.Use, Short: c.Short + " (plugin " + p.name + ")", DisableFlagParsing: true,
			RunE: func(cmd *cobra.Command, args []string) error {
				defer func() { _ = p.Shutdown(context.WithoutCancel(cmd.Context())) }()

				return p.stream(cmd.Context(), sdk.PointCommand, p.name, c.Use, sdk.Args{CommandArgs: args},
					cmd.OutOrStdout())
			},
		})
	}

	return nil
}
