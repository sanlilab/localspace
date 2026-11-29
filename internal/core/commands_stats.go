package core

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/docker/go-units"
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// usageReport is `lo stats`: one sample, and the names of the workspaces and shared instances that own its units.
type usageReport struct {
	Usage  contract.Usage    `json:"usage"`
	Owners map[string]string `json:"owners"`
}

func statsCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:               "stats [<workspace>]",
		ValidArgsFunction: completeArgs(i),
		Short:             "Show the CPU and memory every running service and resource uses, or one workspace's",
		Args:              cobra.MaximumNArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (usageReport, error) {
				c, err := invoke(i)
				if err != nil {
					return usageReport{}, err
				}

				return report(cmd, c, args)
			},
			printUsage,
		),
	}
}

func report(cmd *cobra.Command, c contract.Core, args []string) (usageReport, error) {
	ctx := cmd.Context()
	r := usageReport{Owners: map[string]string{}}

	list, err := c.List(ctx)
	if err != nil {
		return r, err
	}

	for _, ws := range list {
		r.Owners[ws.ID] = ws.Name
	}

	shared, err := c.SharedList(ctx)
	if err != nil {
		return r, err
	}

	for _, s := range shared {
		r.Owners[s.ID] = s.Service + "@" + s.Ref
	}

	if r.Usage, err = c.Usage(ctx); err != nil {
		return r, err
	}

	if len(args) == 0 {
		return r, nil
	}

	ws, err := c.Get(ctx, args[0])
	if err != nil {
		return r, err
	}

	own := r.Usage.Units[:0]
	for _, u := range r.Usage.Units {
		if u.Owner == ws.ID {
			own = append(own, u)
		}
	}

	r.Usage.Units = own

	return r, nil
}

func printUsage(w io.Writer, r usageReport) error {
	h := r.Usage.Host
	_, _ = fmt.Fprintf(w, "host: CPU %.1f%% of %d cores, memory %s of %s\n", h.CPU, h.CPUs,
		units.BytesSize(float64(h.Memory)), units.BytesSize(float64(h.MemoryTotal)))

	for _, e := range r.Usage.Engines {
		line := fmt.Sprintf("%s: CPU %.1f%%, memory %s", e.Engine, e.CPU, units.BytesSize(float64(e.Memory)))
		if e.Capacity.Memory > 0 {
			line += fmt.Sprintf(" of %s (%d CPUs)", units.BytesSize(float64(e.Capacity.Memory)), e.Capacity.CPUs)
		}

		_, _ = fmt.Fprintln(w, line)
	}

	tw := tabwriter.NewWriter(w, 0, 0, tabPadding, ' ', 0)
	_, _ = fmt.Fprintln(tw, "\nOWNER\tUNIT\tCPU\tMEMORY")

	for _, u := range r.Usage.Units {
		owner := r.Owners[u.Owner]
		if owner == "" {
			owner = u.Owner
		}

		_, _ = fmt.Fprintf(tw, "%s\t%s\t%.1f%%\t%s\n", owner, u.Unit, u.CPU, units.BytesSize(float64(u.Memory)))
	}

	return tw.Flush()
}
