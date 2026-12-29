package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/samber/do/v2"
	"github.com/samber/lo"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/selfupdate"
)

func selfUpdateCommand(i do.Injector) *cobra.Command {
	var check bool

	cmd := &cobra.Command{
		Use:   "self-update",
		Short: "Replace this lo, and the plugins you installed, with the newest release, or only look with --check",
		Long: "Download the newest release of localspace from GitHub and replace this lo with it. " +
			"lo checks the download against checksums.txt of the release and runs it one time before it takes its place. " +
			"It replaces each plugin that you installed when the release has a build of it. " +
			"If the dashboard runs, it restarts with the new version. " +
			"If you set GITHUB_TOKEN or GH_TOKEN, lo sends it with each request. " +
			"A lo that Homebrew installed is not replaced: run brew upgrade localspace.",
		Args: cobra.NoArgs,
		RunE: kernel.Handle(func(cmd *cobra.Command, _ []string) (selfupdate.Result, error) {
			v, err := do.InvokeNamed[kernel.VersionInfo](i, kernel.VersionService)
			if err != nil {
				return selfupdate.Result{}, err
			}

			home, err := config.HomeOf(i)
			if err != nil {
				return selfupdate.Result{}, err
			}

			dashboard, err := do.InvokeNamed[contract.Dashboard](i, contract.DashboardService)
			if err != nil {
				return selfupdate.Result{}, err
			}

			bar := newUpdateBar(cmd)
			defer bar.clear()

			return selfupdate.Run(cmd.Context(), selfupdate.Options{
				Version: v.Version, Home: home, Check: check, Plugins: installedPlugins(cmd, i),
				Dashboard: dashboard.Restart, Progress: bar.show,
			})
		}, writeSelfUpdate),
	}
	cmd.Flags().BoolVar(&check, "check", false, "only say if a newer release is out, and change nothing")

	return cmd
}

// installedPlugins are the names of the installed plugins; none when lo cannot list them.
func installedPlugins(cmd *cobra.Command, i do.Injector) []string {
	plugins, err := do.InvokeNamed[contract.Plugins](i, contract.PluginsService)
	if err != nil {
		return nil
	}

	list, err := plugins.List(cmd.Context())
	if err != nil {
		return nil
	}

	return lo.Map(list, func(p contract.Plugin, _ int) string { return p.Name })
}

func writeSelfUpdate(w io.Writer, r selfupdate.Result) error {
	var lines []string

	switch {
	case r.Updated:
		lines = append(lines, fmt.Sprintf("Updated lo from %s to %s.", r.Current, r.Latest))
	case r.Newer:
		lines = append(lines, fmt.Sprintf("lo %s is available (you have %s): lo self-update", r.Latest, r.Current))
	case len(r.Notes) == 0:
		lines = append(lines, fmt.Sprintf("lo %s is the newest release.", r.Current))
	}

	if len(r.Plugins) > 0 {
		lines = append(lines, "Updated the plugins "+strings.Join(r.Plugins, ", ")+".")
	}

	lines = append(lines, r.Notes...)
	_, err := fmt.Fprintln(w, strings.Join(lines, "\n"))

	return err
}
