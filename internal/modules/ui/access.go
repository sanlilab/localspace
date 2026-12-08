package ui

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// codeResult is what `lo ui code` reports: the code and the addresses that sign in with it.
type codeResult struct {
	SignInCode `json:",inline"`

	URLs []string `json:"urls"`
}

func codeCommand(i do.Injector, port *int) *cobra.Command {
	return &cobra.Command{
		Use:   "code",
		Short: "Print a sign-in address for the dashboard on a different machine, with a code that works one time for 5 minutes",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (codeResult, error) {
				var c SignInCode

				local, err := adminCall(cmd.Context(), i, *port, http.MethodPost, "codes", &c)
				if err != nil {
					return codeResult{}, err
				}

				set, err := uiSettings(i, *port)
				if err != nil {
					return codeResult{}, err
				}

				// The proxy's hosts, then this machine's address, which an SSH tunnel also reaches.
				res := codeResult{SignInCode: c, URLs: []string{}}
				for _, h := range set.Hosts {
					res.URLs = append(res.URLs, "https://"+h+"/#code="+c.Code)
				}

				res.URLs = append(res.URLs, local+"#code="+c.Code)

				return res, nil
			},
			func(w io.Writer, c codeResult) error {
				_, _ = fmt.Fprintf(w, "Open one of these addresses before %s. The code works one time.\n",
					c.Expires.Local().Format(time.Kitchen))

				for _, u := range c.URLs {
					_, _ = fmt.Fprintln(w, u)
				}

				return nil
			},
		),
	}
}

func sessionsCommand(i do.Injector, port *int) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sessions",
		Short: "List the browsers that are signed in to the dashboard",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) ([]SessionInfo, error) {
				var list []SessionInfo
				_, err := adminCall(cmd.Context(), i, *port, http.MethodGet, "sessions", &list)

				return list, err
			},
			writeSessions,
		),
	}

	var all bool

	rm := &cobra.Command{
		Use:   "rm [id]",
		Short: "Sign a browser out of the dashboard, or all browsers with --all, and close its open terminals and streams",
		Args:  cobra.MaximumNArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (removed, error) {
				if all == (len(args) == 1) {
					return removed{}, contract.Errorf(contract.Invalid, "give a session id or --all, not both")
				}

				path := "sessions"
				if !all {
					path += "/" + args[0]
				}

				var r removed
				_, err := adminCall(cmd.Context(), i, *port, http.MethodDelete, path, &r)

				return r, err
			},
			func(w io.Writer, r removed) error {
				_, err := fmt.Fprintf(w, "signed out %d sessions\n", r.Removed)

				return err
			},
		),
	}

	rm.Flags().BoolVar(&all, "all", false, "sign out all browsers")
	cmd.AddCommand(rm)

	return cmd
}

func writeSessions(w io.Writer, list []SessionInfo) error {
	tw := kernel.Table(w)
	_, _ = fmt.Fprintln(tw, "ID\tHOST\tLAST USE\tEXPIRES\tBROWSER")

	for _, s := range list {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.ID, s.Host, s.LastSeen.Local().Format(time.DateTime),
			s.Expires.Local().Format(time.DateOnly), s.Agent)
	}

	return tw.Flush()
}

func tokenCommand(i do.Injector, port *int) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Work with the token that lo ui uses to sign in on this machine",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "rotate",
		Short: "Replace the dashboard's token and sign out all browsers",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (health, error) {
				var h health
				_, err := adminCall(cmd.Context(), i, *port, http.MethodPost, "token", &h)

				return h, err
			},
			func(w io.Writer, _ health) error {
				_, err := fmt.Fprintln(w, "replaced the token; lo ui signs in with the new one")

				return err
			},
		),
	})

	return cmd
}

// adminCall starts lo ui serve unless it runs, then calls its admin route path with the install token and decodes
// the answer into out; it returns the server's loopback URL.
func adminCall(ctx context.Context, i do.Injector, port int, method, path string, out any) (string, error) {
	base, files, err := ensureServer(ctx, i, port)
	if err != nil {
		return base, err
	}

	return base, adminRequest(ctx, base, files, method, path, out)
}

// adminRequest calls the admin route path of the server at base with the install token, and decodes the answer
// into out.
func adminRequest(ctx context.Context, base string, files paths, method, path string, out any) error {
	token, err := os.ReadFile(files.token)
	if err != nil {
		return fmt.Errorf("read %s: %w", files.token, err)
	}

	req, err := http.NewRequestWithContext(ctx, method, base+strings.TrimPrefix(adminPrefix, "/")+path, nil)
	if err != nil {
		return fmt.Errorf("call the dashboard: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return contract.Errorf(contract.Unavailable, "call the dashboard: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		var body errorBody
		if json.UnmarshalRead(resp.Body, &body) == nil && body.Error != nil {
			return body.Error
		}

		return contract.Errorf(contract.Unavailable, "the dashboard answered %s", resp.Status)
	}

	if err = json.UnmarshalRead(resp.Body, out); err != nil {
		return fmt.Errorf("read the dashboard's answer: %w", err)
	}

	return nil
}
