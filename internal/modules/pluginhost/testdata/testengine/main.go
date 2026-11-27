// Command testengine is the engine plugin pluginhost's tests run: Exec runs argv on the host, Stats reports fixed
// usage, and the rest does nothing.
package main

import (
	"context"
	"errors"
	"io"
	"os/exec"

	"github.com/sanlilab/localspace/sdk"
)

type engine struct{}

func (engine) Runs() []sdk.RunKind                                 { return []sdk.RunKind{sdk.RunProcess} }
func (engine) Endpoint(context.Context) (string, error)            { return "", nil }
func (engine) HostAlias() string                                   { return "" }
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
	sdk.Serve(sdk.Plugin{Engines: map[string]sdk.Engine{"test": engine{}}})
}
