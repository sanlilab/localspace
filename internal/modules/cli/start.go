package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/samber/do/v2"
	"github.com/samber/lo"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
)

// contextFlag names a development context to a command in place of a workspace.
const contextFlag = "context"

func registerContext(cmd *cobra.Command, i do.Injector, devContext *string, usage string) {
	cmd.Flags().StringVar(devContext, contextFlag, "", usage)
	_ = cmd.RegisterFlagCompletionFunc(contextFlag, completeContexts(i))
}

// orContext takes the arguments that named takes, or none when --context names several workspaces.
func orContext(named cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		switch several := cmd.Flags().Changed(contextFlag); {
		case several && len(args) > 0:
			return contract.Errorf(contract.Invalid, "name a workspace or --%s, not both", contextFlag)
		case several:
			return nil
		}

		return named(cmd, args)
	}
}

// asking calls do until it does not refuse. lift asks the person at the terminal about a refusal, and returns nil when
// their answer lifts it. No refusal comes twice, so the loop ends after at most three.
func asking[T any](do func() (T, error), lift func(error) error) (T, error) {
	out, err := do()

	for err != nil {
		if err = lift(err); err != nil {
			return out, err
		}

		out, err = do()
	}

	return out, nil
}

// start starts the workspace that r names.
func start(cmd *cobra.Command, c contract.Core, r contract.UpRequest) (contract.UpResult, error) {
	r.Progress = writeEvents(cmd.ErrOrStderr())

	return asking(func() (contract.UpResult, error) { return c.Up(cmd.Context(), r) },
		func(err error) error { return proceed(cmd, err, &r) })
}

// started are the workspaces of a context after their start or restart.
type started []contract.UpResult

// Failure reports the failed units of all of them.
func (s started) Failure() error {
	return contract.UpResult{Failed: lo.FlatMap(s, func(r contract.UpResult, _ int) []string {
		return lo.Map(r.Failed, func(unit string, _ int) string { return r.Workspace.Name + "/" + unit })
	})}.Failure()
}

// startContext starts the workspaces of a development context.
func startContext(cmd *cobra.Command, c contract.Core, devContext string, r contract.UpRequest) (started, error) {
	r.Progress = writeEvents(cmd.ErrOrStderr())

	return asking(func() (started, error) { return c.UpContext(cmd.Context(), devContext, r) },
		func(err error) error { return proceed(cmd, err, &r) })
}

func writeEvents(w io.Writer) func(contract.Event) {
	return func(ev contract.Event) { _, _ = fmt.Fprintf(w, "%s %s %s\n", ev.Type, ev.Unit, ev.Message) }
}

// writeResult prints what lo new, lo up and lo down did with one workspace, or with several.
func writeResult(w io.Writer, result any) error {
	switch r := result.(type) {
	case contract.Workspace:
		return writeWorkspace(w, r)
	case contract.UpResult:
		return writeUp(w, r)
	case []contract.Workspace:
		return writeEach(w, r, func(ws contract.Workspace) error { return writeWorkspace(w, ws) })
	case started:
		return writeEach(w, r, func(res contract.UpResult) error { return writeUp(w, res) })
	default:
		return fmt.Errorf("no text for a %T", result)
	}
}

func writeEach[T any](w io.Writer, list []T, write func(T) error) error {
	for i, item := range list {
		if i > 0 {
			_, _ = fmt.Fprintln(w)
		}

		if err := write(item); err != nil {
			return err
		}
	}

	return nil
}

func writeUp(w io.Writer, r contract.UpResult) error {
	writeWarnings(w, r.Warnings)

	if err := writeWorkspace(w, r.Workspace); err != nil {
		return err
	}

	for _, f := range r.Failed {
		_, _ = fmt.Fprintf(w, "failed: %s (lo logs %s %s)\n", f, r.Workspace.Name, f)
	}

	return nil
}

// startNew starts the workspaces that lo new --up just made. A refusal says that they exist, so that nobody makes them
// again.
func startNew[T any](do func() (T, error), again string, made ...contract.Workspace) (T, error) {
	out, err := do()
	if err != nil {
		names := lo.Map(made, func(ws contract.Workspace, _ int) string { return ws.Name })
		err = fmt.Errorf("made %s, but did not start all of it; %s tries again: %w",
			strings.Join(names, " and "), again, err)
	}

	return out, err
}
