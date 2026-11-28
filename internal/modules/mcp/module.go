// Package mcp serves localspace to coding agents over the Model Context Protocol: `lo mcp` speaks MCP on stdin and
// stdout and offers every tool provided as tool.<name>, lo's own (thin calls into the core) and those plugins add.
package mcp

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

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

// Register provides lo's tools and adds `lo mcp`.
func (Module) Register(r *kernel.Registrar) error {
	i := r.Injector()

	for _, t := range builtins(i) {
		do.ProvideNamedValue(i, contract.ToolPrefix+t.Spec().Name, t)
	}

	r.Command(&cobra.Command{
		Use:   "mcp",
		Short: "Serve lo's tools to a coding agent over MCP on stdin and stdout",
		Long: "Serve lo's tools, and those plugins add, to a coding agent over the Model Context Protocol on stdin\n" +
			"and stdout. Register it in the agent as a stdio server running `lo mcp`.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := newServer(i)
			if err != nil {
				return err
			}

			return s.Run(cmd.Context(), &mcp.IOTransport{
				Reader: io.NopCloser(cmd.InOrStdin()), Writer: nopWriteCloser{cmd.OutOrStdout()},
			})
		},
	})

	return nil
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

	var names []string

	for _, svc := range i.ListProvidedServices() {
		if strings.HasPrefix(svc.Service, contract.ToolPrefix) {
			names = append(names, svc.Service)
		}
	}

	slices.Sort(names)

	for _, name := range names {
		t, invokeErr := do.InvokeNamed[contract.Tool](i, name)
		if invokeErr != nil {
			return nil, invokeErr
		}

		spec := t.Spec()
		s.AddTool(
			&mcp.Tool{Name: spec.Name, Description: spec.Description, InputSchema: spec.InputSchema},
			handler(t),
		)
	}

	return s, nil
}

// handler calls t. Its failure is the tool's error result, which the agent reads, as `lo --json` prints one:
// {"error": {"code", "message"}}.
func handler(t contract.Tool) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		input := req.Params.Arguments
		if len(input) == 0 {
			input = json.RawMessage("{}")
		}

		out, err := t.Call(ctx, input)
		if err != nil {
			return errorResult(err), nil
		}

		if len(out) == 0 {
			out = json.RawMessage("null")
		}

		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(out)}}}, nil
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
