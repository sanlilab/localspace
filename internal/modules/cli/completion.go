package cli

import (
	"context"

	"github.com/samber/do/v2"
	"github.com/samber/lo"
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

			names := lo.Map(all, func(ws contract.Workspace, _ int) cobra.Completion { return ws.Name })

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
	return lo.Map(ws.Services, func(s contract.ServiceState, _ int) string { return s.Name })
}

func resourcesIn(ws contract.Workspace) []string {
	return lo.Map(ws.Resources, func(r contract.ResourceState, _ int) string { return r.Name })
}

// unitsIn are a workspace's services and resources, the units logs and runs name.
func unitsIn(ws contract.Workspace) []string {
	return append(servicesIn(ws), resourcesIn(ws)...)
}

// completeOne completes a command's one positional arg with complete.
func completeOne(complete cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		return complete(cmd, args, toComplete)
	}
}

// completeTemplates completes a template name, such as the --template flag's.
func completeTemplates(i do.Injector) cobra.CompletionFunc {
	return completeNames(i, func(ctx context.Context, c contract.Core) ([]string, error) {
		all, err := c.Templates(ctx)

		return lo.Map(all, func(t contract.TemplateSummary, _ int) string { return t.Name }), err
	})
}

// completeProfiles completes the name of a profile.
func completeProfiles(i do.Injector) cobra.CompletionFunc {
	return completeNames(i, func(ctx context.Context, c contract.Core) ([]string, error) {
		all, err := c.Profiles(ctx)

		return lo.Map(all, func(p contract.Profile, _ int) string { return p.Name }), err
	})
}

// completeContexts completes the development context of a workspace.
func completeContexts(i do.Injector) cobra.CompletionFunc {
	return completeNames(i, func(ctx context.Context, c contract.Core) ([]string, error) {
		all, err := c.List(ctx)

		return lo.Uniq(lo.Compact(lo.Map(all, func(ws contract.Workspace, _ int) string { return ws.Context }))), err
	})
}

// completeNames completes a name with those that list finds.
func completeNames(
	i do.Injector,
	list func(ctx context.Context, c contract.Core) ([]string, error),
) cobra.CompletionFunc {
	return func(cmd *cobra.Command, _ []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		c, err := invoke(i)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}

		names, err := list(cmd.Context(), c)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}
