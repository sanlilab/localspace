package core

import (
	"fmt"
	"io"
	"os/exec"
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

func aboutCommand(i do.Injector) *cobra.Command {
	var check bool

	cmd := &cobra.Command{
		Use:   "about",
		Short: "Show this localspace's version and where it keeps things; --check asks whether a newer release exists",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (contract.About, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.About{}, err
				}

				return c.About(cmd.Context(), check)
			},
			writeAbout,
		),
	}
	cmd.Flags().BoolVar(&check, "check", false, "ask the release host for the newest release")

	return cmd
}

func writeAbout(w io.Writer, a contract.About) error {
	if _, err := fmt.Fprintf(w, "version   %s %s/%s %s\nhome      %s\nconfig    %s\n",
		a.Version, a.OS, a.Arch, a.Go, a.Home, a.Config); err != nil {
		return err
	}

	var err error

	switch {
	case a.Update && a.Latest != nil:
		_, err = fmt.Fprintf(w, "update    %s is out: %s\n", a.Latest.Version, a.Latest.URL)
	case a.Check != "":
		_, err = fmt.Fprintf(w, "update    %s\n", a.Check)
	case a.Latest != nil:
		_, err = fmt.Fprintf(w, "update    up to date (latest %s)\n", a.Latest.Version)
	}

	return err
}

func dnsCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dns",
		Short: "Show whether names under the domain reach this machine, and how to set that up",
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
	cmd.AddCommand(dnsSetupCmd(i))

	return cmd
}

// dnsSetupCmd points the system's resolver at localspace's DNS server, once. Writing the resolver file takes an
// administrator, so it runs the command DNSStatus.Runs names with sudo, which asks for the password in this terminal
// (or the settings page's, which runs this command); it shows that command first.
func dnsSetupCmd(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Send the domain's names to localspace's DNS server, once; asks for your password through sudo",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := invoke(i)
			if err != nil {
				return err
			}

			st, err := c.DNS(cmd.Context())
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()

			switch {
			case !st.Needed:
				_, err = fmt.Fprintln(
					out,
					"Nothing to set up: the domain is localhost or public URLs use IP addresses.",
				)

				return err
			case st.Resolver:
				_, err = fmt.Fprintf(out, "Already set up: names under .%s reach localspace's DNS server.\n", st.Domain)

				return err
			case st.Runs == "":
				return contract.Errorf(contract.Unavailable,
					"localspace does not know how to set up the resolver on this system; send .%s to 127.0.0.1",
					st.Domain)
			}

			if _, err = fmt.Fprintf(
				out,
				"Writing the resolver file for .%s with sudo:\n  %s\n",
				st.Domain,
				st.Runs,
			); err != nil {
				return err
			}

			// G204: localspace builds Runs from the validated domain (one DNS label) and port, never from free text.
			sh := exec.CommandContext(cmd.Context(), "/bin/sh", "-c", st.Runs) //nolint:gosec // see above
			sh.Stdin, sh.Stdout, sh.Stderr = cmd.InOrStdin(), out, cmd.ErrOrStderr()

			if err = sh.Run(); err != nil {
				return contract.Errorf(contract.Unavailable, "the resolver setup did not finish: %w", err)
			}

			if st, err = c.DNS(cmd.Context()); err != nil {
				return err
			}

			if !st.Resolver {
				return contract.Errorf(
					contract.Unavailable,
					"the resolver file was written but does not point at the DNS server",
				)
			}

			_, err = fmt.Fprintf(out, "Done: names under .%s now reach localspace's DNS server.\n", st.Domain)

			return err
		},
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
		_, err := fmt.Fprintf(w, "set it up with:\n  %s\n(it runs: %s)\n", d.Setup, d.Runs)

		return err
	}

	return nil
}
