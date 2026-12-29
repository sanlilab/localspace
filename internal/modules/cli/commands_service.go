package cli

import (
	"cmp"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/samber/do/v2"
	"github.com/samber/lo"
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
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.SourceHistory, error) {
				return c.ServiceSource(cmd.Context(), args[0], args[1], limit)
			}),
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
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.CommitDetail, error) {
				return c.ServiceCommit(cmd.Context(), args[0], args[1], args[2])
			}),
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
	var (
		services   []string
		devContext string
		changed    bool
	)

	cmd := &cobra.Command{
		Use:               "restart [<workspace>]",
		ValidArgsFunction: completeArgs(i),
		Short:             "Stop and start the units of a workspace, or only the named services, and make new containers",
		Long: "Stop and start the units of a workspace, or only the named services, and make new containers.\n\n" +
			"With --changed, restart only the running services that lo diff lists: their template, secrets or external parts " +
			"changed after they started. A change in the code of a service does not count. A stopped service stays stopped. " +
			"A service that cannot start again now keeps running, and a warning tells the reason.",
		Args: orContext(cobra.ExactArgs(1)),
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (any, error) {
				progress := writeEvents(cmd.ErrOrStderr())

				switch {
				case cmd.Flags().Changed(contextFlag):
					all, err := c.RestartContext(cmd.Context(), devContext, changed, progress)

					return started(all), err
				case changed:
					return c.RestartChanged(cmd.Context(), args[0], progress)
				}

				return c.Restart(
					cmd.Context(),
					contract.UpRequest{Name: args[0], Services: services, Progress: progress},
				)
			}),
			func(w io.Writer, result any) error {
				if !changed {
					return writeResult(w, result)
				}

				if one, ok := result.(contract.UpResult); ok {
					result = started{one}
				}

				all, _ := result.(started)

				return writeEach(w, all, func(r contract.UpResult) error { return writeRestarted(w, r) })
			},
		),
	}

	cmd.Flags().StringSliceVar(&services, "service", nil,
		"restart only these `service`s, and start the services in their depends_on that are stopped")
	cmd.Flags().
		BoolVar(&changed, "changed", false, "restart only the running services that changed, which lo diff lists")
	cmd.MarkFlagsMutuallyExclusive("service", "changed")
	registerContext(cmd, i, &devContext,
		"restart every workspace of this development `context`, each after those that it uses")
	cmd.MarkFlagsMutuallyExclusive(contextFlag, "service")

	return cmd
}

// writeRestarted prints what lo restart --changed did with a workspace.
func writeRestarted(w io.Writer, r contract.UpResult) error {
	if len(r.Restarted) == 0 && len(r.Warnings) == 0 {
		return writeNoChanges(w, r.Workspace.Name)
	}

	return writeUp(w, r)
}

// superviseCommand is `lo supervise`: the supervisor in the foreground, for a terminal or a service manager, or its
// login service.
func superviseCommand(i do.Injector) *cobra.Command {
	var install, uninstall bool

	cmd := &cobra.Command{
		Use:   "supervise",
		Short: "Start services again when they exit and check their health, until you stop it",
		Long: "Watch the running workspaces and the shared instances. A service with `restart: on-failure` that exits starts again. " +
			"A service with `health` gets a check, and shows as healthy or unhealthy. " +
			"A service that you stopped stays stopped. " +
			"A desktop notification tells you when a service fails, turns unhealthy, uses too much memory, or is healthy again. " +
			"Set `notify: {enabled: false}` in the machine settings to turn the notifications off.\n\n" +
			"When a lockfile that a service watches changes, it installs the dependencies again and starts the service again.\n\n" +
			"One supervisor runs on a machine. `lo ui` and `lo mcp` start one when none runs. Use this command to run\n" +
			"it alone, in a terminal, or from launchd or systemd. When a different supervisor holds the machine, this one\n" +
			"waits and takes over when that one stops.\n\n" +
			"`--install` makes the supervisor start when you log in, and start again when it exits. " +
			"It uses a launchd agent on macOS and a systemd user unit on Linux. " +
			"`--uninstall` removes the agent or the unit.",
		Args: cobra.NoArgs,
		RunE: runCore(i, func(cmd *cobra.Command, c contract.Core, _ []string) error {
			if install || uninstall {
				return setSupervisorService(cmd, c, install)
			}

			return c.Supervise(cmd.Context())
		}),
	}

	cmd.Flags().BoolVar(&install, "install", false, "install the supervisor as a service that starts when you log in")
	cmd.Flags().BoolVar(&uninstall, "uninstall", false, "remove the service that starts the supervisor when you log in")
	cmd.MarkFlagsMutuallyExclusive("install", "uninstall")

	return cmd
}

// setSupervisorService installs the supervisor's login service, or removes it, and says what it did.
func setSupervisorService(cmd *cobra.Command, c contract.Core, install bool) error {
	s, err := c.SetSupervisor(cmd.Context(), contract.SupervisorConfig{Installed: install})
	if err != nil {
		return err
	}

	svc, out := s.Supervisor, cmd.OutOrStdout()

	if install {
		_, err = fmt.Fprintf(
			out,
			"Installed %s (%s). The supervisor starts when you log in, and again when it exits.\n",
			svc.Name,
			svc.File,
		)

		return err
	}

	_, err = fmt.Fprintf(out, "Removed %s. No supervisor service starts when you log in.\n", svc.Name)

	return err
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
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.OpenedIn, error) {
				return c.OpenIn(cmd.Context(), args[0], args[1], editor)
			}),
			func(w io.Writer, o contract.OpenedIn) error {
				_, err := fmt.Fprintf(w, "opened %s in %s\n", o.Dir, o.Editor)

				return err
			},
		),
	}

	cmd.Flags().StringVar(&editor, "in", "", "the ID of the app to open the directory in (default: the suggested IDE)")

	return cmd
}

// editorsCommand is `lo editors`: the apps lo edit can open a service's directory in.
func editorsCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:               "editors <workspace> <service>",
		ValidArgsFunction: completeArgs(i, servicesIn),
		Short:             "List the apps on this machine in which lo edit can open the directory of a service",
		Args:              cobra.ExactArgs(2), //nolint:mnd // workspace and service
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) ([]contract.Editor, error) {
				return c.Editors(cmd.Context(), args[0], args[1])
			}),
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
		Short: "Show each workspace and shared instance with the references of its services",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, _ []string) (contract.Graph, error) {
				return c.Graph(cmd.Context())
			}),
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

	labels := nodeLabels(g)

	for _, group := range g.Groups {
		if _, err := fmt.Fprintf(w, "%s %s (%s)\n", group.Kind, group.Name, group.Status); err != nil {
			return err
		}

		for _, n := range group.Nodes {
			to := lo.Map(uses[n.ID], func(id string, _ int) string { return cmp.Or(labels[id], id) })

			if _, err := fmt.Fprintln(w, nodeLine(n, labels[n.ID], to)); err != nil {
				return err
			}
		}
	}

	return nil
}

// nodeLabels are the names that links show for the nodes that run elsewhere: booking@remote:staging.
func nodeLabels(g contract.Graph) map[string]string {
	labels := map[string]string{}

	for _, group := range g.Groups {
		for _, n := range group.Nodes {
			switch {
			case n.Kind == contract.NodeRemote:
				labels[n.ID] = n.Name
			case n.Remote != nil:
				labels[n.ID] = n.Name + "@" + n.Remote.Label()
			}
		}
	}

	return labels
}

// nodeLine is a node with its address, its server and what it references, to.
func nodeLine(n contract.GraphNode, label string, to []string) string {
	line := fmt.Sprintf("  %s %s", n.Name, n.Address)
	if n.Remote != nil {
		line = fmt.Sprintf("  %s %s (%s)", cmp.Or(label, n.Name), n.Address, n.Status)
	}

	if len(n.Aliases) > 0 {
		line += " also " + strings.Join(n.Aliases, ", ")
	}

	if n.Server != nil {
		line += " on " + n.Server.Name
	}

	if len(to) > 0 {
		line += " -> " + strings.Join(to, ", ")
	}

	return line
}
