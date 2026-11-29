package core

import (
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
)

// namesIn lists names in a workspace, such as its services, to complete an argument with.
type namesIn func(contract.Workspace) []string

// completeArgs completes a command's positional args: the first with the workspaces' names, the one after it with
// next[0] of that workspace, and so on; later args get no candidates. File names are never offered.
func completeArgs(i do.Injector, next ...namesIn) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > len(next) {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		c, err := invoke(i)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}

		if len(args) == 0 {
			all, listErr := c.List(cmd.Context())
			if listErr != nil {
				return nil, cobra.ShellCompDirectiveError
			}

			names := make([]cobra.Completion, 0, len(all))
			for _, ws := range all {
				names = append(names, ws.Name)
			}

			return names, cobra.ShellCompDirectiveNoFileComp
		}

		ws, err := c.Get(cmd.Context(), args[0])
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}

		return next[len(args)-1](ws), cobra.ShellCompDirectiveNoFileComp
	}
}

func servicesIn(ws contract.Workspace) []string {
	names := make([]string, 0, len(ws.Services))
	for _, s := range ws.Services {
		names = append(names, s.Name)
	}

	return names
}

func resourcesIn(ws contract.Workspace) []string {
	names := make([]string, 0, len(ws.Resources))
	for _, r := range ws.Resources {
		names = append(names, r.Name)
	}

	return names
}

// unitsIn are a workspace's services and resources, the units logs and runs name.
func unitsIn(ws contract.Workspace) []string {
	return append(servicesIn(ws), resourcesIn(ws)...)
}

// completeTemplateArg completes a command's one positional arg, a template name.
func completeTemplateArg(i do.Injector) cobra.CompletionFunc {
	templates := completeTemplates(i)

	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		return templates(cmd, args, toComplete)
	}
}

// completeTemplates completes a template name, such as the --template flag's.
func completeTemplates(i do.Injector) cobra.CompletionFunc {
	return func(cmd *cobra.Command, _ []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		c, err := invoke(i)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}

		all, err := c.Templates(cmd.Context())
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}

		names := make([]cobra.Completion, 0, len(all))
		for _, t := range all {
			names = append(names, t.Name)
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}
