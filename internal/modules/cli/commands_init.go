package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// initCommand is `lo init`: draft a template from the repositories under the current directory.
func initCommand(i do.Injector) *cobra.Command {
	var req contract.DraftRequest

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Draft a template from the git repositories in the current directory and below it (experimental)",
		Long: "Draft a template from the git repositories in the current directory and below it. It reads compose files, " +
			".env files, monorepo workspace files and the framework of each service. A `# lo init:` comment marks " +
			"each guess in the file. This command is experimental. The result is a first draft, so review it before use.",
		Args: cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (contract.TemplateDraft, error) {
				c, err := invoke(i)
				if err != nil {
					return contract.TemplateDraft{}, err
				}

				drafter, ok := c.(contract.TemplateDrafter)
				if !ok {
					return contract.TemplateDraft{}, contract.Errorf(contract.Unavailable,
						"this lo cannot draft a template from the directories of this machine")
				}

				if req.Dir, err = os.Getwd(); err != nil {
					return contract.TemplateDraft{}, fmt.Errorf("find the current directory: %w", err)
				}

				progress := newDraftProgress(cmd)
				defer progress.stop()

				progress.warn()
				req.Progress = progress.step

				return drafter.DraftTemplate(cmd.Context(), req)
			},
			writeDraft,
		),
	}

	cmd.Flags().StringVar(&req.Name, "name", "", "the template name (default: the name of the current directory)")
	cmd.Flags().BoolVar(&req.Force, "force", false, "replace a template of that name in the first template directory")
	cmd.Flags().BoolVar(&req.DryRun, "dry-run", false, "print the draft and do not write it")

	return cmd
}

func writeDraft(w io.Writer, d contract.TemplateDraft) error {
	if d.File == "" {
		_, err := io.WriteString(w, d.YAML)

		return err
	}

	_, err := fmt.Fprintf(w, "Wrote %s\n%d %s review (marked # lo init: in the file)\nNext: lo template validate %s\n",
		d.File, d.Guesses, plural(d.Guesses, "place needs", "places need"), d.Template)

	return err
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}
