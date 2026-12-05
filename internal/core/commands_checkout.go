package core

import (
	"fmt"
	"io"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// checkoutCommand is `lo checkout <workspace>` and `lo checkout --release`. Both take or give back ports and aliases
// on this machine, which can cut off what reaches them now, so each shows what it will do and asks first.
func checkoutCommand(i do.Injector) *cobra.Command {
	var release, hosts, yes bool

	cmd := &cobra.Command{
		Use:               "checkout <workspace> | --release",
		ValidArgsFunction: completeArgs(i),
		Short:             "Forward the ports of the template (3000, 5432, ...) and point its aliases to this workspace, or stop",
		Long: "Forward the ports of the template (3000, 5432, ...) on 127.0.0.1 to this workspace, and take them from the\n" +
			"workspace that has them. Also point each alias of the template, a fixed host name, to the service of this\n" +
			"workspace. The workspace that had the alias keeps running at its normal URL. With --hosts, lo moves\n" +
			"the aliases only. With --release, lo stops forwarding the ports and frees the aliases. Before it changes\n" +
			"anything, each form shows the changes and waits for a confirmation.",
		Args: func(_ *cobra.Command, args []string) error {
			if release && (len(args) > 0 || hosts) || !release && len(args) != 1 {
				return contract.Errorf(contract.Invalid,
					"lo checkout takes a workspace, with or without --hosts, or --release and nothing else")
			}

			return nil
		},
		RunE: runCore(i, func(cmd *cobra.Command, c contract.Core, args []string) error {
			if release {
				return kernel.Handle(func(cmd *cobra.Command, _ []string) (contract.Held, error) {
					return releaseCheckout(cmd, c, yes)
				}, writeReleased)(cmd, args)
			}

			return kernel.Handle(func(cmd *cobra.Command, args []string) (contract.CheckoutResult, error) {
				return checkout(cmd, c, args[0], hosts, yes)
			}, writeCheckout)(cmd, args)
		}),
	}

	cmd.Flags().BoolVar(&release, "release", false,
		"stop forwarding the template ports and free the aliases, whichever workspace has them")
	cmd.Flags().BoolVar(&hosts, "hosts", false, "move the aliases only, not the ports")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip the confirmation prompt")

	return cmd
}

// checkout shows the plan on stderr and asks, unless yes; a port another program holds refuses it before asking.
func checkout(cmd *cobra.Command, c contract.Core, name string, hosts, yes bool) (contract.CheckoutResult, error) {
	plan, err := c.CheckoutPlan(cmd.Context(), name, hosts)
	if err != nil {
		return contract.CheckoutResult{}, err
	}

	for _, p := range plan.Ports {
		if p.BusyBy != "" {
			return contract.CheckoutResult{}, contract.Errorf(contract.Conflict,
				"port %d is in use by %s, which localspace did not start; stop it to check the port out", p.Port,
				p.BusyBy)
		}
	}

	if !yes {
		writePlan(cmd.ErrOrStderr(), plan)

		if err = confirm(cmd, false, "Check these out? [y/N] "); err != nil {
			return contract.CheckoutResult{}, err
		}
	}

	return c.Checkout(cmd.Context(), name, hosts)
}

// releaseCheckout lists on stderr what stops reaching the workspace that holds the ports and aliases and asks,
// unless yes.
func releaseCheckout(cmd *cobra.Command, c contract.Core, yes bool) (contract.Held, error) {
	held, err := c.Checkouts(cmd.Context())
	if err != nil || held.Empty() {
		return held, err
	}

	if !yes {
		w := cmd.ErrOrStderr()
		for _, h := range held.Ports {
			_, _ = fmt.Fprintf(w, "127.0.0.1:%d stops reaching %s/%s\n", h.Port, h.Workspace, h.Unit)
		}

		for _, h := range held.Aliases {
			_, _ = fmt.Fprintf(w, "%s stops reaching %s/%s\n", h.Host, h.Workspace, h.Service)
		}

		if err = confirm(cmd, false, "Release these? [y/N] "); err != nil {
			return contract.Held{}, err
		}
	}

	return c.ReleaseCheckout(cmd.Context())
}

// writePlan tells what a checkout will forward, take from another workspace, skip and free.
func writePlan(w io.Writer, plan contract.CheckoutPlan) {
	_, _ = fmt.Fprintf(w, "lo checkout %s:\n", plan.Workspace)

	for _, p := range plan.Ports {
		line := fmt.Sprintf("  127.0.0.1:%d → %s/%s", p.Port, plan.Workspace, p.Unit)
		if p.From != nil {
			line += fmt.Sprintf(", taken from %s/%s", p.From.Workspace, p.From.Unit)
		}

		_, _ = fmt.Fprintln(w, line)
	}

	for _, a := range plan.Aliases {
		line := fmt.Sprintf("  %s → %s/%s", a.Host, plan.Workspace, a.Service)
		if a.From != nil {
			line += fmt.Sprintf(", taken from %s/%s, which keeps running", a.From.Workspace, a.From.Service)
		}

		_, _ = fmt.Fprintln(w, line)
	}

	for _, s := range plan.Skipped {
		_, _ = fmt.Fprintf(w, "  skipped %d: %s all listen on it\n", s.Port, strings.Join(s.Units, ", "))
	}

	for _, h := range plan.Released {
		_, _ = fmt.Fprintf(w, "  released 127.0.0.1:%d, which stops reaching %s/%s\n", h.Port, h.Workspace, h.Unit)
	}

	for _, h := range plan.ReleasedAliases {
		_, _ = fmt.Fprintf(w, "  released %s, which stops reaching %s/%s\n", h.Host, h.Workspace, h.Service)
	}
}

// writeCheckout prints the ports and aliases a checkout points at the workspace and the ports it skipped.
func writeCheckout(w io.Writer, r contract.CheckoutResult) error {
	for _, p := range r.Ports {
		_, _ = fmt.Fprintf(w, "127.0.0.1:%d → %s/%s\n", p.Port, r.Workspace, p.Unit)
	}

	for _, a := range r.Aliases {
		_, _ = fmt.Fprintf(w, "%s → %s/%s\n", a.Host, r.Workspace, a.Service)
	}

	for _, s := range r.Skipped {
		_, _ = fmt.Fprintf(w, "skipped %d: %s all listen on it; give them different ports in the template\n",
			s.Port, strings.Join(s.Units, ", "))
	}

	return nil
}

// writeReleased prints the ports and aliases a release freed.
func writeReleased(w io.Writer, held contract.Held) error {
	if held.Empty() {
		_, err := fmt.Fprintln(w, "nothing was checked out")

		return err
	}

	for _, h := range held.Ports {
		_, _ = fmt.Fprintf(w, "released 127.0.0.1:%d (%s/%s)\n", h.Port, h.Workspace, h.Unit)
	}

	for _, h := range held.Aliases {
		_, _ = fmt.Fprintf(w, "released %s (%s/%s)\n", h.Host, h.Workspace, h.Service)
	}

	return nil
}
