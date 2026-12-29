package cli

import (
	"cmp"
	"fmt"
	"io"
	"strings"

	"github.com/samber/do/v2"
	"github.com/samber/lo"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// newArgs takes the name of the workspace, which a dry run can go without, and wants a template or a profile.
func newArgs(flags *newFlags, dryRun *bool) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if flags.req.Template == "" && flags.profile == "" {
			return contract.Errorf(contract.Invalid,
				"give --template <template> or --profile <profile>; lo template ls and lo profiles list them")
		}

		if *dryRun {
			return nil
		}

		return cobra.MinimumNArgs(1)(cmd, args)
	}
}

// planNew is `lo new --dry-run`: what the workspace would need and do on this machine.
func planNew(i do.Injector, flags *newFlags, yes *bool) func(*cobra.Command, []string) error {
	return kernel.Handle(
		withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.Plan, error) {
			name := ""
			if len(args) > 0 && !strings.Contains(args[0], "=") {
				name, args = args[0], args[1:]
			}

			req, err := flags.request(args)
			if err != nil {
				return contract.Plan{}, err
			}

			req.Name, req.AllowDomains = name, *yes

			p, err := c.Plan(cmd.Context(), req)
			writeWarnings(cmd.ErrOrStderr(), withoutMatch(req.Match, lo.Map(p.Repos,
				func(r contract.PlanRepo, _ int) contract.Source {
					return contract.Source{Repo: r.Repo, Ref: r.Ref, ChosenBy: r.ChosenBy}
				})))

			return p, err
		}),
		writeNewPlan,
	)
}

func writeNewPlan(w io.Writer, p contract.Plan) error {
	tw := kernel.Table(w)
	row := func(cells ...string) { _, _ = fmt.Fprintln(tw, strings.Join(cells, "\t")) }

	for _, r := range p.Repos {
		row("repo", r.Repo, cmp.Or(r.Ref, "-"), repoCell(r))
	}

	for _, s := range p.Services {
		row("service", s.Name, planRunCell(s), planPlaceCell(s.Remote, s.Shared))
	}

	for _, r := range p.Resources {
		row("resource", r.Name, r.Kind, planPlaceCell(r.Remote, r.Isolation == contract.Database))
	}

	for _, e := range p.External {
		row("external", e.Name, cmp.Or(e.Source, e.URL, "-"), e.Status)
	}

	for _, e := range p.Engines {
		status := contract.PlanOK
		if e.Problem != "" {
			status = contract.PlanMissing
		}

		row("engine", e.Name, "", string(status))
	}

	for _, r := range p.Requires {
		row("program", strings.TrimSpace(cmp.Or(r.Bin, r.Lib, r.Check)+" "+r.Version), r.Service, string(r.Status))
	}

	for _, s := range p.Secrets {
		row("secret", s.Path, strings.Join(s.UsedBy, ","), string(s.Status))
	}

	for _, v := range p.Variables {
		row("variable", v.Name, strings.Join(v.UsedBy, ","), string(v.Status))
	}

	if err := tw.Flush(); err != nil {
		return err
	}

	if len(p.Absent) > 0 {
		_, _ = fmt.Fprintf(w, "\nleft out: %s\n", strings.Join(p.Absent, ", "))
	}

	if p.Ready {
		_, err := fmt.Fprintln(w, "\nNothing is missing.")

		return err
	}

	_, err := fmt.Fprintf(w, "\nproblems:\n  %s\n", strings.Join(p.Problems, "\n  "))

	return err
}

func repoCell(r contract.PlanRepo) string {
	switch {
	case r.Problem != "":
		return "problem"
	case r.Clone:
		return "to clone from " + r.URL
	}

	return r.Dir
}

func planRunCell(s contract.PlanService) string {
	if s.Remote != nil {
		return s.Remote.Label()
	}

	return cmp.Or(string(s.Run), "known after the clone")
}

// planPlaceCell says whether a unit starts here, in an instance or a server that workspaces share, or is elsewhere.
func planPlaceCell(remote *contract.RemoteUnit, shared bool) string {
	switch {
	case remote != nil:
		return remote.Status
	case shared:
		return "starts, shared"
	}

	return "starts"
}
