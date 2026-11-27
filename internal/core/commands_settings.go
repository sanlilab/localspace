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

func settingsCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "settings",
		Short: "Show the machine settings the dashboard's settings page edits: how public URLs are named, and the DNS they need",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (contract.Settings, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.Settings{}, err
				}

				return c.Settings(cmd.Context())
			},
			writeSettings,
		),
	}
}

func dnsCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "dns",
		Short: "Show whether names under the domain reach this machine, and the command that sets that up",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (contract.DNSStatus, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.DNSStatus{}, err
				}

				return c.DNS(cmd.Context())
			},
			writeDNSStatus,
		),
	}
}

func writeSettings(w io.Writer, s contract.Settings) error {
	p := s.Proxy

	_, err := fmt.Fprintf(w, `proxy     %s
address   %s
domain    %s
host      %s
https     %t
ip        %s
ports     http %d, https %d, dns %d
example   %s
`, p.Provider, p.Address, p.Domain, p.Host, p.HTTPS, p.IP, p.HTTPPort, p.HTTPSPort, p.DNSPort, s.Example)
	if err != nil {
		return err
	}

	if err = writeDNSStatus(w, s.DNS); err != nil {
		return err
	}

	if len(s.Restart) > 0 {
		_, err = fmt.Fprintf(w, "restart   %s still carry the old public URLs; lo restart them\n",
			strings.Join(s.Restart, ", "))
	}

	return err
}

func writeDNSStatus(w io.Writer, d contract.DNSStatus) error {
	if !d.Needed {
		_, err := fmt.Fprintln(w, "dns       not needed: the domain is localhost or public URLs use IP addresses")

		return err
	}

	resolver := "not set up"
	if d.Resolver {
		resolver = "set up"
	}

	running := "not running"
	if d.Running {
		running = "running"
	}

	if _, err := fmt.Fprintf(
		w,
		"dns       *.%s: server %s, system resolver %s\n",
		d.Domain,
		running,
		resolver,
	); err != nil {
		return err
	}

	if d.Setup != "" {
		_, err := fmt.Fprintf(w, "set it up with:\n  %s\n", d.Setup)

		return err
	}

	return nil
}
