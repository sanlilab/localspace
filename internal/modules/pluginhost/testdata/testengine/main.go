// Command testengine is the engine plugin pluginhost's tests run: Exec runs argv on the host, Stats reports fixed
// usage, and the rest does nothing. With TESTENGINE_TOOL_SCHEMA set, it also adds the tool test_tool with that
// input schema.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"

	"github.com/sanlilab/localspace/sdk"
)

type engine struct{}

func (engine) Runs() []sdk.RunKind                                 { return []sdk.RunKind{sdk.RunProcess} }
func (engine) Endpoint(context.Context) (string, error)            { return "", nil }
func (engine) HostAlias() string {
	// A plugin that stopped answering: what lo asks without a deadline of its own must still come back.
	if os.Getenv("TESTENGINE_HANGS") != "" {
		select {}
	}

	return "test.internal"
}
func (engine) Start(context.Context, sdk.Unit) (sdk.Handle, error) { return sdk.Handle{}, nil }
func (engine) Status(context.Context, sdk.Unit, sdk.Handle) (string, error) {
	return sdk.UnitMissing, nil
}
func (engine) Stop(context.Context, sdk.Unit, sdk.Handle) error   { return nil }
func (engine) Remove(context.Context, sdk.Unit, sdk.Handle) error { return nil }

func (engine) Logs(context.Context, sdk.Unit, sdk.Handle, bool, io.Writer) error { return nil }

func (engine) Exec(ctx context.Context, _ sdk.Unit, _ sdk.Handle, argv []string, stdio sdk.Stdio) (int, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdio.In, stdio.Out, stdio.Err
	sdk.EndGroupOnCancel(cmd)

	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), nil
	}

	return 0, err
}

func (engine) EnsureVolume(context.Context, string, string, string) (bool, error) { return false, nil }
func (engine) RemoveVolume(context.Context, string, string, string) error         { return nil }
func (engine) RemoveOwner(context.Context, string, string) error                  { return nil }

func (engine) Stats(_ context.Context, _ string, handles []sdk.Handle) (map[int]sdk.Stats, error) {
	out := map[int]sdk.Stats{}
	for i := range handles {
		out[i] = sdk.Stats{CPU: 12.5, Memory: 1 << 20}
	}

	return out, nil
}

func (engine) Capacity(context.Context, string) (sdk.Capacity, error) {
	return sdk.Capacity{CPUs: 2}, nil
}

func main() {
	p := sdk.Plugin{Engines: map[string]sdk.Engine{"test": engine{}}}

	if raw := os.Getenv("TESTENGINE_TOOL_SCHEMA"); raw != "" {
		var schema map[string]any
		_ = json.Unmarshal([]byte(raw), &schema)

		p.Tools = map[string]sdk.Tool{"test_tool": {
			InputSchema: schema,
			Run:         func(context.Context, json.RawMessage) (any, error) { return nil, nil },
		}}
	}

	sdk.Serve(p)
}
