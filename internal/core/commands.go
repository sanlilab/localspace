package core

import (
	"fmt"
	"io"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

func templateCommand(i do.Injector) *cobra.Command {
	parent := &cobra.Command{Use: "template", Short: "Work with templates"}
	parent.AddCommand(&cobra.Command{
		Use:   "validate <template>",
		Short: "Check a template's fields, values and references without starting anything",
		Args:  cobra.ExactArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.TemplateReport, error) {
				c, err := do.InvokeNamed[contract.Core](i, ServiceName)
				if err != nil {
					return contract.TemplateReport{}, err
				}

				return c.ValidateTemplate(cmd.Context(), args[0])
			},
			writeTemplateReport,
		),
	})

	return parent
}

// writeTemplateReport prints one problem per line as file:line:column: message, the form editors jump to.
func writeTemplateReport(w io.Writer, r contract.TemplateReport) error {
	if len(r.Problems) == 0 {
		_, err := fmt.Fprintf(w, "%s: template %s is valid\n", r.File, r.Template)

		return err
	}

	for _, p := range r.Problems {
		pos := r.File
		if p.Line > 0 {
			pos = fmt.Sprintf("%s:%d", pos, p.Line)
		}

		if p.Column > 0 {
			pos = fmt.Sprintf("%s:%d", pos, p.Column)
		}

		if _, err := fmt.Fprintf(w, "%s: %s\n", pos, p.Message); err != nil {
			return err
		}
	}

	return nil
}
