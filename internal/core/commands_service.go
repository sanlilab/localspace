package core

import (
	"fmt"
	"io"
	"time"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// defaultCommits is how many commits `lo commits` shows unless told otherwise.
const defaultCommits = 20

// commitsCommand is `lo commits`: a service's source, its unsaved work and its latest commits.
func commitsCommand(i do.Injector) *cobra.Command {
	var limit int

	cmd := &cobra.Command{
		Use:   "commits <workspace> <service>",
		Short: "Show where a service's code comes from, work not saved elsewhere, and its latest commits",
		Args:  cobra.ExactArgs(2), //nolint:mnd // workspace and service
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.SourceHistory, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.SourceHistory{}, err
				}

				return c.ServiceSource(cmd.Context(), args[0], args[1], limit)
			},
			func(w io.Writer, h contract.SourceHistory) error {
				checkout := h.Source.Path
				if checkout == "" {
					checkout = h.Source.Worktree
				}

				_, _ = fmt.Fprintf(w, "%s from %s at %s (%s)\n", h.Service, h.Source.Repo, h.Source.Ref, checkout)

				for _, u := range h.Unsaved {
					_, _ = fmt.Fprintf(w, "  unsaved: %s\n", u)
				}

				for _, cm := range h.Commits {
					_, _ = fmt.Fprintf(w, "%.7s %s %s: %s\n", cm.SHA, cm.At.Local().Format(time.DateOnly), cm.Author,
						cm.Subject)
				}

				return nil
			},
		),
	}

	cmd.Flags().IntVarP(&limit, "number", "n", defaultCommits, "how many commits")

	return cmd
}

// restartCommand is `lo restart`: down, then up, of a workspace or some of its services.
func restartCommand(i do.Injector) *cobra.Command {
	var services []string

	cmd := &cobra.Command{
		Use:   "restart <workspace>",
		Short: "Stop and start a workspace's services again, all or the named ones",
		Args:  cobra.ExactArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.UpResult, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.UpResult{}, err
				}

				if _, err = c.Down(cmd.Context(), args[0], services); err != nil {
					return contract.UpResult{}, err
				}

				return c.Up(cmd.Context(), contract.UpRequest{
					Name: args[0], Services: services,
					Progress: func(ev contract.Event) {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s %s\n", ev.Type, ev.Unit, ev.Message)
					},
				})
			},
			func(w io.Writer, r contract.UpResult) error { return writeWorkspace(w, r.Workspace) },
		),
	}

	cmd.Flags().StringSliceVar(&services, "service", nil, "restart only these services")

	return cmd
}
