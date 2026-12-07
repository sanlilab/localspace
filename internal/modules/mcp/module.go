// Package mcp serves localspace to coding agents over the Model Context Protocol: `lo mcp` speaks MCP on stdin and
// stdout and offers every tool provided as tool.<name>, lo's own (thin calls into the core) and those plugins add.
package mcp

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/samber/do/v2"
	"github.com/samber/lo"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the module's name.
const ServiceName = "mcp"

// instructions is what an agent's client reads when it connects.
//
//go:embed instructions.md
var instructions string

// Module plugs the MCP server into the kernel. It is registered before pluginhost, so that a plugin's tool named
// as one of lo's is refused.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides lo's tools and what the dashboard shows of the server, and adds `lo mcp`.
func (Module) Register(r *kernel.Registrar) error {
	i := r.Injector()

	for _, t := range builtins(i) {
		do.ProvideNamedValue(i, contract.ToolPrefix+t.Spec().Name, t)
	}

	do.ProvideNamedValue[contract.MCP](i, contract.MCPService, info{i: i})

	r.Command(&cobra.Command{
		Use:   "mcp",
		Short: "Serve lo's tools to a coding agent over MCP on stdin and stdout",
		Long: "Serve the tools of lo, and the tools that plugins add, to a coding agent over the Model Context Protocol on\n" +
			"stdin and stdout. Register it in the agent as a stdio server that runs `lo mcp`. It is off until you turn it\n" +
			"on in the dashboard's Settings › MCP, or with `mcp: {enabled: true}` in `config.yaml`.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := ensureEnabled(i); err != nil {
				return err
			}

			s, err := newServer(i)
			if err != nil {
				return err
			}

			ctx, cancel := context.WithCancel(cmd.Context())

			var background sync.WaitGroup

			background.Go(func() { recordUsage(ctx, i) })
			background.Go(func() { supervise(ctx, i) })

			// The kernel shuts the store down once the command returns, so the background work ends first.
			defer background.Wait()
			defer cancel()

			return s.Run(ctx, &mcp.IOTransport{
				Reader: io.NopCloser(cmd.InOrStdin()), Writer: nopWriteCloser{cmd.OutOrStdout()},
			})
		},
	})

	return nil
}

// recordUsage records what the running workspaces use while an agent works, now and every
// [config.UsageRecordEvery], so their templates' averages grow on a machine where the dashboard does not run.
func recordUsage(ctx context.Context, i do.Injector) {
	c, err := do.InvokeNamed[contract.Core](i, contract.CoreService)
	if err != nil {
		return
	}

	record := func() { _ = c.RecordUsage(ctx) }

	record()
	kernel.Every(ctx, config.UsageRecordEvery, record)
}

// supervise supervises the running workspaces while an agent works, unless another lo already does.
func supervise(ctx context.Context, i do.Injector) {
	c, err := do.InvokeNamed[contract.Core](i, contract.CoreService)
	if err != nil {
		return
	}

	_ = c.Supervise(ctx)
}

// newServer offers every tool the injector holds now; a plugin installed later adds its tools to the next session.
func newServer(i do.Injector) (*mcp.Server, error) {
	v, err := do.InvokeNamed[kernel.VersionInfo](i, kernel.VersionService)
	if err != nil {
		return nil, err
	}

	s := mcp.NewServer(
		&mcp.Implementation{Name: "localspace", Title: "localspace", Version: v.Version},
		&mcp.ServerOptions{Instructions: instructions, Capabilities: &mcp.ServerCapabilities{}},
	)

	ts, err := tools(i)
	if err != nil {
		return nil, err
	}

	for _, t := range ts {
		spec := t.Spec()
		s.AddTool(&mcp.Tool{
			Name: spec.Name, Description: spec.Description, InputSchema: spec.InputSchema,
			Annotations: annotations(spec.Effect),
		}, handler(i, t))
	}

	return s, nil
}

// annotations tell clients what a tool does, so they ask before a call that may lose data. No effect sends none:
// MCP then assumes the tool may change and destroy anything.
func annotations(e contract.ToolEffect) *mcp.ToolAnnotations {
	destructive := e == contract.ToolDestroys

	switch e {
	case contract.ToolReads:
		return &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}
	case contract.ToolChanges, contract.ToolDestroys:
		return &mcp.ToolAnnotations{DestructiveHint: &destructive}
	default:
		return nil
	}
}

// tools is every tool the injector holds now, lo's and the plugins', by name.
func tools(i do.Injector) ([]contract.Tool, error) {
	names := lo.FilterMap(i.ListProvidedServices(), func(svc do.ServiceDescription, _ int) (string, bool) {
		return svc.Service, strings.HasPrefix(svc.Service, contract.ToolPrefix)
	})

	slices.Sort(names)

	ts := make([]contract.Tool, 0, len(names))

	for _, name := range names {
		t, err := do.InvokeNamed[contract.Tool](i, name)
		if err != nil {
			return nil, err
		}

		ts = append(ts, t)
	}

	return ts, nil
}

// ensureEnabled refuses while the server is off in the machine settings.
func ensureEnabled(i do.Injector) error {
	settings, err := config.LiveOf(i)
	if err != nil {
		return err
	}

	if settings.Get().MCP.Enabled {
		return nil
	}

	return contract.Errorf(contract.Conflict,
		"lo's MCP server is off; turn it on in the dashboard's Settings › MCP, or set mcp: {enabled: true} in %s",
		settings.File())
}

// info implements [contract.MCP].
type info struct {
	i do.Injector
}

// SetEnabled implements [contract.MCP].
func (n info) SetEnabled(ctx context.Context, enabled bool) (contract.MCPInfo, error) {
	settings, err := config.LiveOf(n.i)
	if err != nil {
		return contract.MCPInfo{}, err
	}

	if err = settings.SaveMCP(config.MCPSettings{Enabled: enabled}); err != nil {
		return contract.MCPInfo{}, err
	}

	return n.Info(ctx)
}

// Info implements [contract.MCP]: the tools come from the plugins' descriptions, so no plugin starts.
func (n info) Info(ctx context.Context) (contract.MCPInfo, error) {
	settings, err := config.LiveOf(n.i)
	if err != nil {
		return contract.MCPInfo{}, err
	}

	exe, err := os.Executable()
	if err != nil {
		return contract.MCPInfo{}, fmt.Errorf("find this lo binary: %w", err)
	}

	// Started as ./bin/lo, the path holds the ./ until cleaned.
	exe = filepath.Clean(exe)

	owners := map[string]string{}

	plugins, err := do.InvokeNamed[contract.Plugins](n.i, contract.PluginsService)
	if err == nil {
		list, listErr := plugins.List(ctx)
		if listErr != nil {
			return contract.MCPInfo{}, listErr
		}

		for _, p := range list {
			for _, s := range p.Provides {
				owners[s] = p.Name
			}
		}
	} else if !errors.Is(err, do.ErrServiceNotFound) {
		return contract.MCPInfo{}, err
	}

	ts, err := tools(n.i)
	if err != nil {
		return contract.MCPInfo{}, err
	}

	out := contract.MCPInfo{
		Enabled: settings.Get().MCP.Enabled, Command: exe, Tools: make([]contract.MCPTool, 0, len(ts)),
	}

	for _, t := range ts {
		spec := t.Spec()
		out.Tools = append(out.Tools, contract.MCPTool{
			Name: spec.Name, Description: spec.Description, Plugin: owners[contract.ToolPrefix+spec.Name],
			Effect: spec.Effect,
		})
	}

	return out, nil
}

// handler calls t while the server is on. Its failure is the tool's error result, which the agent reads, as
// `lo --json` prints one: {"error": {"code", "message"}}.
func handler(i do.Injector, t contract.Tool) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Turned off while this session runs: the setting holds at once, not at the client's next start.
		if err := ensureEnabled(i); err != nil {
			return errorResult(err), nil
		}

		input := req.Params.Arguments
		if len(input) == 0 {
			input = json.RawMessage("{}")
		}

		out, err := t.Call(ctx, input, progress(ctx, req))
		if err != nil {
			return errorResult(err), nil
		}

		if len(out) == 0 {
			out = json.RawMessage("null")
		}

		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(out)}}}, nil
	}
}

// progress sends each step of a call as a progress notification, when the client gave the call a progress token.
// Steps may come from several goroutines; each gets the next number.
func progress(ctx context.Context, req *mcp.CallToolRequest) contract.ToolProgress {
	token := req.Params.GetProgressToken()
	if token == nil {
		return func(string) {}
	}

	var (
		mu   sync.Mutex
		step float64
	)

	return func(message string) {
		mu.Lock()
		defer mu.Unlock()

		step++
		_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
			ProgressToken: token, Message: message, Progress: step,
		})
	}
}

type errorBody struct {
	Error errorInfo `json:"error"`
}

type errorInfo struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

func errorResult(err error) *mcp.CallToolResult {
	info := errorInfo{Message: err.Error()}
	if coded, ok := errors.AsType[codedError](err); ok {
		info.Code = coded.ErrorCode()
	}

	b, _ := json.Marshal(errorBody{Error: info}) //nolint:errchkjson // two strings always encode.

	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}
}

// codedError is an error with a code, such as a [contract.Error] or a plugin's.
type codedError interface {
	error
	ErrorCode() string
}

// nopWriteCloser keeps the transport from closing the command's stdout.
type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
