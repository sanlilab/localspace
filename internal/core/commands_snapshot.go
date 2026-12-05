package core

import (
	"fmt"
	"io"
	"strings"

	"github.com/docker/go-units"
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

func snapshotCommand(i do.Injector) *cobra.Command {
	var resources []string

	cmd := &cobra.Command{
		Use:               "snapshot <workspace> [name]",
		ValidArgsFunction: completeArgs(i),
		Short:             "Save the data of the resources of a workspace with a name",
		Long: "Save the data of the resources of a workspace with a name. Without a name, lo uses the time.\n" +
			"The resources must run. A resource of a kind that cannot be saved is listed as skipped.",
		Args: cobra.RangeArgs(1, 2), //nolint:mnd // workspace and an optional name
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.Snapshot, error) {
				req := contract.SnapshotRequest{Workspace: args[0], Resources: resources}
				if len(args) > 1 {
					req.Name = args[1]
				}

				return c.Snapshot(cmd.Context(), req)
			}),
			func(w io.Writer, s contract.Snapshot) error {
				_, _ = fmt.Fprintf(
					w,
					"snapshot %s of %s saved (%s)\n",
					s.Name,
					s.Workspace,
					units.HumanSize(float64(s.Size)),
				)

				return writeSnapshotResources(w, s)
			},
		),
	}

	cmd.Flags().StringArrayVarP(&resources, "resource", "r", nil, "save only this resource, repeatable")
	cmd.AddCommand(snapshotListCommand(i), snapshotRemoveCommand(i))

	return cmd
}

func snapshotListCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:               "ls [workspace]",
		ValidArgsFunction: completeArgs(i),
		Short:             "List the snapshots of a workspace, or of all workspaces",
		Args:              cobra.MaximumNArgs(1),
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) ([]contract.Snapshot, error) {
				workspace := ""
				if len(args) > 0 {
					workspace = args[0]
				}

				return c.Snapshots(cmd.Context(), workspace)
			}),
			writeSnapshots,
		),
	}
}

func snapshotRemoveCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:               "rm <workspace> <name>",
		ValidArgsFunction: completeSnapshotArgs(i),
		Short:             "Delete a snapshot",
		Args:              cobra.ExactArgs(2), //nolint:mnd // workspace and name
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.Snapshot, error) {
				return contract.Snapshot{
					Workspace: args[0],
					Name:      args[1],
				}, c.SnapshotRemove(
					cmd.Context(),
					args[0],
					args[1],
				)
			}),
			func(w io.Writer, s contract.Snapshot) error {
				_, err := fmt.Fprintf(w, "snapshot %s of %s removed\n", s.Name, s.Workspace)

				return err
			},
		),
	}
}

func restoreCommand(i do.Injector) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:               "restore <workspace> <name> [resource ...]",
		ValidArgsFunction: completeSnapshotArgs(i),
		Short:             "Replace the data of a workspace's resources with a snapshot",
		Long: "Replace the data of a workspace's resources with a snapshot, all its resources or the ones you name.\n" +
			"The services that use them stop first and start again after.",
		Args: cobra.MinimumNArgs(2), //nolint:mnd // workspace and name
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.Snapshot, error) {
				question := fmt.Sprintf("Replace the data of %s with snapshot %s? [y/N] ", args[0], args[1])
				if err := confirm(cmd, yes, question); err != nil {
					return contract.Snapshot{}, err
				}

				return c.Restore(cmd.Context(), contract.RestoreRequest{
					Workspace: args[0], Name: args[1], Resources: args[2:],
				})
			}),
			func(w io.Writer, s contract.Snapshot) error {
				_, _ = fmt.Fprintf(w, "snapshot %s restored in %s\n", s.Name, s.Workspace)

				return writeSnapshotResources(w, s)
			},
		),
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip the confirmation prompt")

	return cmd
}

// completeSnapshotArgs completes the workspace, then the names of its snapshots, then the resources of that snapshot.
func completeSnapshotArgs(i do.Injector) cobra.CompletionFunc {
	workspaces := completeArgs(i)

	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return workspaces(cmd, args, toComplete)
		}

		c, err := invoke(i)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}

		snaps, err := c.Snapshots(cmd.Context(), args[0])
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}

		var names []cobra.Completion

		for _, s := range snaps {
			switch {
			case len(args) == 1:
				names = append(names, s.Name)
			case s.Name == args[1]:
				for _, r := range s.Resources {
					names = append(names, r.Name)
				}
			}
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// writeSnapshotResources lists what a snapshot holds: each resource with its size, or why it is skipped.
func writeSnapshotResources(w io.Writer, s contract.Snapshot) error {
	tw := kernel.Table(w)

	for _, r := range s.Resources {
		detail := units.HumanSize(float64(r.Bytes))
		if r.Skipped != "" {
			detail = "skipped: " + r.Skipped
		}

		_, _ = fmt.Fprintf(tw, "  %s\t%s\t%s\n", r.Name, r.Kind, detail)
	}

	return tw.Flush()
}

// writeSnapshots prints snapshots in a table.
func writeSnapshots(w io.Writer, list []contract.Snapshot) error {
	if len(list) == 0 {
		_, err := fmt.Fprintln(w, "no snapshots")

		return err
	}

	tw := kernel.Table(w)
	_, _ = fmt.Fprintln(tw, "WORKSPACE\tNAME\tCREATED\tSIZE\tRESOURCES")

	for _, s := range list {
		var names []string

		for _, r := range s.Resources {
			if r.Skipped == "" {
				names = append(names, r.Name)
			}
		}

		_, _ = fmt.Fprintf(
			tw,
			"%s\t%s\t%s\t%s\t%s\n",
			s.Workspace,
			s.Name,
			s.Created.Local().Format("2006-01-02 15:04"),
			units.HumanSize(float64(s.Size)),
			strings.Join(names, ", "),
		)
	}

	return tw.Flush()
}
