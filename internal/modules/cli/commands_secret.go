package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

func secretCheckCommand(i do.Injector) *cobra.Command {
	var flags newFlags

	cmd := &cobra.Command{
		Use:   "check [--template <template> [service=remote:<name>|service=<url>|part=workspace:<name> ...]]",
		Short: "Check that the store has the secrets that the services of a template read",
		Long: "Check that the store has the secrets that the services of a template read, and exit with 1 when one is " +
			"missing. The arguments mean the same as in lo new. A service on a remote reads no secrets here, but the " +
			"remote can have secrets of its own. Without --template, the command checks the .localspace.yaml of the git " +
			"worktree that you are in, as lo up does. The command creates and starts nothing. It prints the paths of " +
			"secrets and never their values.",
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.SecretCheck, error) {
				req, err := flags.request(args)
				if err != nil {
					return contract.SecretCheck{}, err
				}

				if req.Deps == contract.DepsAsk {
					req.Deps = contract.DepsWith
				}

				if req.Template != "" {
					return c.CheckSecrets(cmd.Context(), req)
				}

				if len(req.Picks) > 0 || len(req.Attrs) > 0 {
					return contract.SecretCheck{}, contract.Errorf(contract.Invalid,
						"name a template with --template to say where its services run")
				}

				dir, err := os.Getwd()
				if err != nil {
					return contract.SecretCheck{}, fmt.Errorf("find the current directory: %w", err)
				}

				return c.CheckRepoSecrets(cmd.Context(), dir, req.Services, req.Deps)
			}),
			writeSecretCheck,
		),
	}

	cmd.Flags().StringVar(&flags.req.Template, "template", "", "the `template` to check")
	_ = cmd.RegisterFlagCompletionFunc("template", completeTemplates(i))
	cmd.Flags().StringSliceVar(&flags.req.Services, "service", nil,
		"check only these `service`s and the services that they need, repeatable")
	cmd.Flags().BoolVar(&flags.deps.without, "no-deps", false, "leave out the services that the selected ones need")
	cmd.Flags().StringArrayVar(&flags.attrs, "attr", nil,
		"unit.attribute=value for the remote of a service or resource, repeatable")

	return cmd
}

func writeSecretCheck(w io.Writer, s contract.SecretCheck) error {
	if len(s.Secrets) == 0 && len(s.Problems) == 0 {
		_, err := fmt.Fprintln(w, "the services read no secrets")

		return err
	}

	tw := kernel.Table(w)
	_, _ = fmt.Fprintln(tw, "SECRET\tSERVICES\tSTATUS")

	for _, secret := range s.Secrets {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", secret.Path, strings.Join(secret.UsedBy, ","), secret.Status)
	}

	return tw.Flush()
}
