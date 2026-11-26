package contract

import "context"

// Core is the orchestration service. The CLI's commands and the ui module's API both call it and get the same
// values back.
type Core interface {
	// ValidateTemplate checks the named template statically, without starting anything. Problems in the template
	// are data in the report; the error is for a template that cannot be found or read.
	ValidateTemplate(ctx context.Context, name string) (TemplateReport, error)
}

// TemplateReport is the result of checking one template.
type TemplateReport struct {
	Template string    `json:"template"`
	File     string    `json:"file"`
	Problems []Problem `json:"problems"`
}

// Failure reports a template with problems as an invalid request, so `lo template validate` exits non-zero after
// listing them.
func (r TemplateReport) Failure() error {
	if len(r.Problems) == 0 {
		return nil
	}

	if len(r.Problems) == 1 {
		return Errorf(Invalid, "template %s has 1 problem", r.Template)
	}

	return Errorf(Invalid, "template %s has %d problems", r.Template, len(r.Problems))
}

// Problem is one mistake in a template, at the line and column of the value it is about.
type Problem struct {
	Line    int    `json:"line"`
	Column  int    `json:"column,omitempty"`
	Path    string `json:"path,omitempty"` // such as "services.booking.env.DATABASE_URL"
	Message string `json:"message"`
}
