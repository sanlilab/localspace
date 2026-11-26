package core

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

func upCommand(i do.Injector) *cobra.Command {
	var (
		services []string
		envFlags []string
	)

	cmd := &cobra.Command{
		Use:   "up [<workspace>]",
		Short: "Materialize sources, provision resources and start services until they are ready",
		Args:  cobra.MaximumNArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.UpResult, error) {
				flags, err := parseEnv(envFlags)
				if err != nil {
					return contract.UpResult{}, err
				}

				c, err := invoke(i)
				if err != nil {
					return contract.UpResult{}, err
				}

				name, err := workspaceArg(cmd, c, args, true)
				if err != nil {
					return contract.UpResult{}, err
				}

				return c.Up(cmd.Context(), contract.UpRequest{
					Name: name, Services: services, Env: flags,
					Progress: func(ev contract.Event) {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s %s\n", ev.Type, ev.Unit, ev.Message)
					},
				})
			},
			func(w io.Writer, r contract.UpResult) error {
				if err := writeWorkspace(w, r.Workspace); err != nil {
					return err
				}

				for _, f := range r.Failed {
					_, _ = fmt.Fprintf(w, "failed: %s (lo logs %s %s)\n", f, r.Workspace.Name, f)
				}

				return nil
			},
		),
	}

	cmd.Flags().StringSliceVar(&services, "service", nil, "start only these services and what they need")
	cmd.Flags().StringArrayVar(&envFlags, "env", nil, "service.KEY=value for this run, repeatable")

	return cmd
}

// workspaceArg is the workspace a command names or, without a name, the worktree-mode workspace of the current
// directory, which up records when it is new.
func workspaceArg(cmd *cobra.Command, c contract.Core, args []string, create bool) (string, error) {
	if len(args) > 0 {
		return args[0], nil
	}

	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("find the current directory: %w", err)
	}

	return c.WorkspaceAt(cmd.Context(), dir, create)
}

func downCommand(i do.Injector) *cobra.Command {
	var services []string

	cmd := &cobra.Command{
		Use:   "down [<workspace>]",
		Short: "Stop a workspace's processes and containers; keep worktrees, data and ports",
		Args:  cobra.MaximumNArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.Workspace, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.Workspace{}, err
				}

				name, err := workspaceArg(cmd, c, args, false)
				if err != nil {
					return contract.Workspace{}, err
				}

				return c.Down(cmd.Context(), name, services)
			},
			writeWorkspace,
		),
	}

	cmd.Flags().StringSliceVar(&services, "service", nil, "stop only these services")

	return cmd
}

func logsCommand(i do.Injector) *cobra.Command {
	var follow bool

	cmd := &cobra.Command{
		Use:   "logs <workspace> [unit ...]",
		Short: "Print the logs of a workspace's services and resources",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := invoke(i)
			if err != nil {
				return err
			}

			return c.Logs(cmd.Context(), args[0], args[1:], follow, func(line contract.LogLine) error {
				return kernel.Emit(cmd, line, func(w io.Writer) error {
					_, writeErr := fmt.Fprintf(w, "%s | %s\n", line.Unit, line.Line)

					return writeErr
				})
			})
		},
	}

	cmd.Flags().BoolVarP(&follow, "follow", "f", false, "keep printing new lines")

	return cmd
}

func dbCommand(i do.Injector) *cobra.Command {
	var yes bool

	reset := &cobra.Command{
		Use:   "reset <workspace> <resource>",
		Short: "Re-create a resource from its seed; its data is lost",
		Args:  cobra.ExactArgs(2), //nolint:mnd // workspace and resource
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.ResourceState, error) {
				if err := confirm(cmd, yes, fmt.Sprintf("Re-create %s from its seed? [y/N] ", args[1])); err != nil {
					return contract.ResourceState{}, err
				}

				c, err := invoke(i)
				if err != nil {
					return contract.ResourceState{}, err
				}

				return c.DBReset(cmd.Context(), args[0], args[1])
			},
			func(w io.Writer, r contract.ResourceState) error {
				_, err := fmt.Fprintf(w, "%s %s re-created (%s)\n", r.Kind, r.Name, r.Status)

				return err
			},
		),
	}

	reset.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask")

	parent := &cobra.Command{Use: "db", Short: "Work with a workspace's resources"}
	parent.AddCommand(reset)

	return parent
}

// confirm asks on a terminal unless yes is set, and refuses without a terminal.
func confirm(cmd *cobra.Command, yes bool, question string) error {
	if yes {
		return nil
	}

	in, ok := cmd.InOrStdin().(*os.File)
	if !ok || !term.IsTerminal(int(in.Fd())) {
		return contract.Errorf(contract.Conflict, "lo %s needs --yes when not run interactively", cmd.CommandPath()[3:])
	}

	_, _ = fmt.Fprint(cmd.ErrOrStderr(), question)

	answer, _ := bufio.NewReader(in).ReadString('\n')
	if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
		return contract.Errorf(contract.Conflict, "cancelled")
	}

	return nil
}

func execCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "exec <workspace> <service> -- <command> [args ...]",
		Short: "Run a command in a service's directory with its env, or inside its container",
		Args:  cobra.MinimumNArgs(3), //nolint:mnd // workspace, service and a command
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := invoke(i)
			if err != nil {
				return err
			}

			code, err := c.Exec(cmd.Context(), args[0], args[1], args[2:], contract.Stdio{
				In: cmd.InOrStdin(), Out: cmd.OutOrStdout(), Err: cmd.ErrOrStderr(),
			})
			if err != nil {
				return err
			}

			if code != 0 {
				return &kernel.ExitError{Code: code}
			}

			return nil
		},
	}
}
