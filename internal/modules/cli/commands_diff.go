package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// serviceDiff is a running service with the fields that have another value than when it started.
type serviceDiff struct {
	Service string            `json:"service"`
	Changes []contract.Change `json:"changes"`
}

// diffReport is `lo diff`: the services that a restart changes, each with its fields.
type diffReport struct {
	Workspace string        `json:"workspace"`
	Services  []serviceDiff `json:"services"`
}

// diffCommand is `lo diff`: how running services compare with what their template gives them now.
func diffCommand(i do.Injector) *cobra.Command {
	var devContext string

	cmd := &cobra.Command{
		Use:               "diff [<workspace> [<service>...]]",
		ValidArgsFunction: completeArgs(i, servicesIn),
		Short:             "Compare running services with their template",
		Long: "A running service keeps the values it started with. Show each field that has a different value now: the command," +
			" setup, image, env, ports, mounts and the sources of external parts. A secret shows as changed. " +
			"The services listed are the ones that a restart changes. A service that is not running has no differences.",
		Args: orContext(cobra.MinimumNArgs(1)),
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (any, error) {
				if cmd.Flags().Changed(contextFlag) {
					return diffContext(cmd.Context(), c, devContext)
				}

				ws, err := c.Get(cmd.Context(), args[0])
				if err != nil {
					return nil, err
				}

				return diffOf(ws, args[1:])
			}),
			func(w io.Writer, result any) error {
				if all, ok := result.([]diffReport); ok {
					return writeDiff(w, merged(all, devContext))
				}

				one, _ := result.(diffReport)

				return writeDiff(w, one)
			},
		),
	}

	registerContext(cmd, i, &devContext, "compare the services of every workspace of this development `context`")

	return cmd
}

// diffContext are the reports of the workspaces of a development context.
func diffContext(ctx context.Context, c contract.Core, devContext string) ([]diffReport, error) {
	all, err := c.List(ctx)
	if err != nil {
		return nil, err
	}

	out := []diffReport{}

	for _, ws := range all {
		if devContext == "" || ws.Context != devContext {
			continue
		}

		r, _ := diffOf(ws, nil)
		out = append(out, r)
	}

	if len(out) == 0 {
		return nil, contract.Errorf(contract.NotFound, "no workspace in context %q", devContext)
	}

	return out, nil
}

// merged is all as one report, in which the name of a service has that of its workspace before it.
func merged(all []diffReport, devContext string) diffReport {
	out := diffReport{Workspace: "context " + devContext}

	for _, r := range all {
		for _, s := range r.Services {
			s.Service = r.Workspace + "/" + s.Service
			out.Services = append(out.Services, s)
		}
	}

	return out
}

// diffOf is the report of workspace ws for the named services, all of them when none is named.
func diffOf(ws contract.Workspace, names []string) (diffReport, error) {
	r := diffReport{Workspace: ws.Name, Services: []serviceDiff{}}

	for _, n := range names {
		if !slices.ContainsFunc(ws.Services, func(s contract.ServiceState) bool { return s.Name == n }) {
			return r, contract.Errorf(contract.NotFound, "no service %s in %s", n, ws.Name)
		}
	}

	for _, s := range ws.Services {
		if len(s.Changes) > 0 && (len(names) == 0 || slices.Contains(names, s.Name)) {
			r.Services = append(r.Services, serviceDiff{Service: s.Name, Changes: s.Changes})
		}
	}

	return r, nil
}

func writeDiff(w io.Writer, r diffReport) error {
	if len(r.Services) == 0 {
		return writeNoChanges(w, r.Workspace)
	}

	names := make([]string, 0, len(r.Services))

	for _, s := range r.Services {
		names = append(names, s.Service)

		if _, err := fmt.Fprintln(w, s.Service); err != nil {
			return err
		}

		for _, c := range s.Changes {
			if _, err := fmt.Fprintf(w, "  %s: %s\n", c.Field, describeChange(c)); err != nil {
				return err
			}
		}
	}

	_, err := fmt.Fprintf(w, "\nA restart changes: %s\n", strings.Join(names, ", "))

	return err
}

func writeNoChanges(w io.Writer, workspace string) error {
	_, err := fmt.Fprintf(w, "No running service of %s differs from its template.\n", workspace)

	return err
}

// describeChange is a change as a line tells it: was -> now, and for a secret only that it changed.
func describeChange(c contract.Change) string {
	secret := c.Was == contract.Masked || c.Now == contract.Masked

	switch {
	case secret && c.Was == "":
		return "added (secret)"
	case secret && c.Now == "":
		return "removed (secret)"
	case secret:
		return "changed (secret)"
	}

	return fmt.Sprintf("%s -> %s", cmp.Or(quoted(c.Was), "(none)"), cmp.Or(quoted(c.Now), "(none)"))
}

func quoted(v string) string {
	if v == "" {
		return ""
	}

	return fmt.Sprintf("%q", v)
}
