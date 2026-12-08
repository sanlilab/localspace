package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// stopCommand is `lo stop`: everything lo runs for this home stops, and nothing is removed.
func stopCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop everything lo runs: the dashboard, the supervisor, the workspaces, the proxy and the DNS server",
		Long: "Stop the dashboard (lo ui serve), the supervisor's login service until you log in again, every running " +
			"workspace, the port forwards of the checkout, the proxy and the DNS server. Nothing is removed: lo up " +
			"starts a workspace and what it needs again, and lo ui starts the dashboard.\n\n" +
			"A supervisor that lo mcp or a terminal runs keeps running until that command ends.",
		Args: cobra.NoArgs,
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, _ []string) (contract.Stopped, error) {
				// The dashboard goes first: its own supervisor and the work its pages started end with it.
				ran, dashErr := stopDashboard(cmd, i)

				out, err := c.Stop(cmd.Context())
				out.Dashboard = ran

				return out, errors.Join(dashErr, err)
			}),
			writeStopped,
		),
	}
}

func stopDashboard(cmd *cobra.Command, i do.Injector) (bool, error) {
	d, err := do.InvokeNamed[contract.Dashboard](i, contract.DashboardService)
	if err != nil {
		return false, err
	}

	ran, err := d.Stop(cmd.Context())
	if err != nil {
		return ran, fmt.Errorf("dashboard: %w", err)
	}

	return ran, nil
}

func writeStopped(w io.Writer, s contract.Stopped) error {
	var lines []string

	if s.Dashboard {
		lines = append(lines, "stopped the dashboard; lo ui starts it again")
	}

	if s.Supervisor {
		lines = append(lines, "stopped the supervisor until you log in again; lo supervise --install starts it now")
	}

	if len(s.Workspaces) > 0 {
		lines = append(lines, "stopped "+strings.Join(s.Workspaces, ", "))
	}

	if len(s.Checkout.Ports) > 0 || len(s.Checkout.Aliases) > 0 {
		ports := make([]string, 0, len(s.Checkout.Ports))
		for _, p := range s.Checkout.Ports {
			ports = append(ports, strconv.Itoa(p.Port))
		}

		lines = append(lines, fmt.Sprintf("released the checkout (ports %s); lo checkout takes it again",
			strings.Join(ports, ", ")))
	}

	switch {
	case s.Proxy && s.DNS:
		lines = append(lines, "stopped the proxy and the DNS server")
	case s.Proxy:
		lines = append(lines, "stopped the proxy")
	case s.DNS:
		lines = append(lines, "stopped the DNS server")
	}

	if len(lines) == 0 {
		lines = append(lines, "nothing was running")
	}

	_, err := fmt.Fprintln(w, strings.Join(lines, "\n"))

	return err
}
