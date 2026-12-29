package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// profilesCommand is `lo profiles`: the profiles that the services of the templates are in, or all that one brings.
func profilesCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:               "profiles [<profile>]",
		ValidArgsFunction: completeOne(completeProfiles(i)),
		Short:             "List the profiles, or show the services of one and what they need",
		Long: "List the profiles that the services of the templates are in. With the name of a profile, show the " +
			"services that lo new --profile brings of each template, the services and resources that they need, and " +
			"which of them are on a remote.",
		Args: cobra.MaximumNArgs(1),
		RunE: listOrOne(i, contract.Core.Profiles, contract.Core.Profile, writeProfiles, writeProfile),
	}
}

func writeProfiles(w io.Writer, list []contract.Profile) error {
	if len(list) == 0 {
		_, err := fmt.Fprintln(w, "no profiles: write profiles: [<profile>] at each service that is in one")

		return err
	}

	tw := kernel.Table(w)
	_, _ = fmt.Fprintln(tw, "PROFILE\tTEMPLATE\tSERVICES")

	for _, p := range list {
		for _, t := range p.Templates {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", p.Name, t.Template, strings.Join(t.Services, ", "))
		}
	}

	return tw.Flush()
}

// writeProfile prints a line for each service and resource that p brings, those that are in it first.
func writeProfile(w io.Writer, p contract.Profile) error {
	tw := kernel.Table(w)
	_, _ = fmt.Fprintln(tw, "TEMPLATE\tNAME\tKIND\tWHERE\tNEEDED BY")

	for _, t := range p.Templates {
		for _, name := range t.Services {
			_, _ = fmt.Fprintf(tw, "%s\t%s\tservice\there\t-\n", t.Template, name)
		}

		for _, n := range t.Needs {
			where := "here"
			if n.Remote != "" {
				where = contract.RemoteUnit{Name: n.Remote}.Label()
			}

			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", t.Template, n.Name, n.Kind, where, strings.Join(n.By, ", "))
		}
	}

	if err := tw.Flush(); err != nil {
		return err
	}

	_, err := fmt.Fprintf(w, "\nlo new <workspace> --profile %s --up makes and starts them\n", p.Name)

	return err
}
