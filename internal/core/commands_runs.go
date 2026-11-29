package core

import (
	"fmt"
	"io"
	"time"

	"github.com/docker/go-units"
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// runsRemoved is what `lo runs --rm` deleted.
type runsRemoved struct {
	Unit    string `json:"unit"`
	Removed int    `json:"removed"`
}

// runsCommand is `lo runs`: the logs a unit's earlier runs left, kept when it started again.
func runsCommand(i do.Injector) *cobra.Command {
	var remove bool

	cmd := &cobra.Command{
		Use:               "runs <workspace> <unit> [<run>]",
		ValidArgsFunction: completeArgs(i, unitsIn),
		Short:             "List the logs of the earlier runs of a unit, print one, or delete them with --rm",
		Args:              cobra.RangeArgs(2, 3), //nolint:mnd // workspace, unit and an optional run
		RunE: runCore(i, func(cmd *cobra.Command, c contract.Core, args []string) error {
			switch {
			case remove:
				return kernel.Handle(func(cmd *cobra.Command, args []string) (runsRemoved, error) {
					n, rmErr := c.RemoveLogRuns(cmd.Context(), args[0], args[1], args[2:])

					return runsRemoved{Unit: args[1], Removed: n}, rmErr
				}, func(w io.Writer, r runsRemoved) error {
					_, printErr := fmt.Fprintf(w, "removed %d runs of %s\n", r.Removed, r.Unit)

					return printErr
				})(cmd, args)
			case len(args) == 3: //nolint:mnd // a run is named
				return c.LogRun(cmd.Context(), args[0], args[1], args[2], func(line contract.LogLine) error {
					return kernel.Emit(cmd, line, func(w io.Writer) error {
						_, printErr := fmt.Fprintln(w, line.Line)

						return printErr
					})
				})
			}

			return kernel.Handle(func(cmd *cobra.Command, args []string) ([]contract.LogRun, error) {
				return c.LogRuns(cmd.Context(), args[0], args[1])
			}, printRuns)(cmd, args)
		}),
	}

	cmd.Flags().BoolVar(&remove, "rm", false, "delete the named run, or all runs of the unit")

	return cmd
}

func printRuns(w io.Writer, runs []contract.LogRun) error {
	tw := kernel.Table(w)
	_, _ = fmt.Fprintln(tw, "RUN\tSTARTED\tENDED\tSIZE")

	for _, r := range runs {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.ID, r.StartedAt.Local().Format(time.DateTime),
			r.EndedAt.Local().Format(time.DateTime), units.BytesSize(float64(r.Size)))
	}

	return tw.Flush()
}
