package core

import (
	"fmt"
	"io"
	"strings"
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
		Use:               "commits <workspace> <service>",
		ValidArgsFunction: completeArgs(i, servicesIn),
		Short:             "Show where a service's code comes from, work not saved elsewhere, and its latest commits",
		Args:              cobra.ExactArgs(2), //nolint:mnd // workspace and service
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

// commitCommand is `lo commit`: one commit of a service's source, its message, changed files and patch.
func commitCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:               "commit <workspace> <service> <sha>",
		ValidArgsFunction: completeArgs(i, servicesIn),
		Short:             "Show one commit of a service's source: its message, the files it changed and its patch",
		Args:              cobra.ExactArgs(3), //nolint:mnd // workspace, service and commit
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.CommitDetail, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.CommitDetail{}, err
				}

				return c.ServiceCommit(cmd.Context(), args[0], args[1], args[2])
			},
			func(w io.Writer, d contract.CommitDetail) error {
				_, _ = fmt.Fprintf(w, "%s %s %s\n%s\n", d.SHA, d.At.Local().Format(time.DateTime), d.Author, d.Subject)
				if d.Body != "" {
					_, _ = fmt.Fprintf(w, "\n%s\n", d.Body)
				}

				_, err := fmt.Fprintf(w, "\n%s\n", d.Patch)

				return err
			},
		),
	}
}

// restartCommand is `lo restart`: down, then up, of a workspace or some of its services.
func restartCommand(i do.Injector) *cobra.Command {
	var services []string

	cmd := &cobra.Command{
		Use:               "restart <workspace>",
		ValidArgsFunction: completeArgs(i),
		Short:             "Stop and start a workspace again, every unit or the named services; containers are created anew",
		Args:              cobra.ExactArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.UpResult, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.UpResult{}, err
				}

				return c.Restart(cmd.Context(), contract.UpRequest{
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

// editCommand is `lo edit`: a service's directory opened in an editor, an IDE, the file manager or a terminal.
func editCommand(i do.Injector) *cobra.Command {
	var editor string

	cmd := &cobra.Command{
		Use:               "edit <workspace> <service>",
		ValidArgsFunction: completeArgs(i, servicesIn),
		Short:             "Open a service's directory in an editor, IDE, file manager or terminal (lo editors lists them)",
		Args:              cobra.ExactArgs(2), //nolint:mnd // workspace and service
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.OpenedIn, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.OpenedIn{}, err
				}

				return c.OpenIn(cmd.Context(), args[0], args[1], editor)
			},
			func(w io.Writer, o contract.OpenedIn) error {
				_, err := fmt.Fprintf(w, "opened %s in %s\n", o.Dir, o.Editor)

				return err
			},
		),
	}

	cmd.Flags().StringVar(&editor, "in", "", "the app to open it in, by ID; empty takes the suggested IDE")

	return cmd
}

// editorsCommand is `lo editors`: the apps lo edit can open a service's directory in.
func editorsCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:               "editors <workspace> <service>",
		ValidArgsFunction: completeArgs(i, servicesIn),
		Short:             "List the apps on this machine lo edit can open a service's directory in",
		Args:              cobra.ExactArgs(2), //nolint:mnd // workspace and service
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) ([]contract.Editor, error) {
				c, err := invoke(i)
				if err != nil {
					return nil, err
				}

				return c.Editors(cmd.Context(), args[0], args[1])
			},
			func(w io.Writer, list []contract.Editor) error {
				for _, e := range list {
					mark := ""
					if e.Suggested {
						mark = " (suggested)"
					}

					if _, err := fmt.Fprintf(w, "%-10s %-14s %s%s\n", e.ID, e.Name, e.Kind, mark); err != nil {
						return err
					}
				}

				return nil
			},
		),
	}
}

// graphCommand is `lo graph`: what runs where and what references what, the dashboard's flow page as text.
func graphCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "graph",
		Short: "Show every workspace and shared instance with what its services reference",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (contract.Graph, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.Graph{}, err
				}

				return c.Graph(cmd.Context())
			},
			writeGraph,
		),
	}
}

// writeGraph prints each group with its nodes, and under each node what it references.
func writeGraph(w io.Writer, g contract.Graph) error {
	uses := map[string][]string{}
	for _, l := range g.Links {
		uses[l.From] = append(uses[l.From], l.To)
	}

	p := g.Proxy
	if _, err := fmt.Fprintf(w, "proxy %s %s (%s) -> %s\n", p.Name, p.Address, p.Status,
		strings.Join(uses[contract.GraphProxyID], ", ")); err != nil {
		return err
	}

	for _, group := range g.Groups {
		if _, err := fmt.Fprintf(w, "%s %s (%s)\n", group.Kind, group.Name, group.Status); err != nil {
			return err
		}

		for _, n := range group.Nodes {
			line := fmt.Sprintf("  %s %s", n.Name, n.Address)
			if n.Server != nil {
				line += " on " + n.Server.Name
			}
			if to := uses[n.ID]; len(to) > 0 {
				line += " -> " + strings.Join(to, ", ")
			}

			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
		}
	}

	return nil
}
