package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/draft"
	"github.com/sanlilab/localspace/internal/core/template"
)

// draftRequest is what `lo init` asks for.
type draftRequest struct {
	// Dir is the directory whose repositories are drafted; Name the template's name, Dir's base name when empty.
	Dir      string
	Name     string
	Force    bool
	DryRun   bool
	Progress draft.Progress
}

const (
	templateDirMode  = 0o750
	templateFileMode = 0o600
)

// draftTemplate drafts a template from the repositories in req.Dir and below, writes it into the
// first template directory, unless it is a dry run, and validates it as lo new would.
func (c *Core) draftTemplate(_ context.Context, req draftRequest) (contract.TemplateDraft, error) {
	name := req.Name
	if name == "" {
		name = filepath.Base(req.Dir)
	}

	target, err := c.draftTarget(name, req)
	if err != nil {
		return contract.TemplateDraft{}, err
	}

	home, _ := os.UserHomeDir()

	root, err := os.OpenRoot(req.Dir)
	if err != nil {
		return contract.TemplateDraft{}, fmt.Errorf("open %s: %w", req.Dir, err)
	}
	defer root.Close()

	// os.Root, not os.DirFS: a symlink inside the directory must not lead the scan out of it.
	res, err := draft.Make(root.FS(), draft.Input{Name: name, Root: req.Dir, Home: home, Now: time.Now()},
		req.Progress)
	if err != nil {
		return contract.TemplateDraft{}, err
	}

	out := contract.TemplateDraft{
		Template: name, YAML: string(res.YAML), Steps: res.Steps, Guesses: res.Guesses, Problems: []contract.Problem{},
	}

	if req.DryRun {
		scratch, tmpErr := os.MkdirTemp("", "lo-init-")
		if tmpErr != nil {
			return contract.TemplateDraft{}, fmt.Errorf("make a directory to validate the draft in: %w", tmpErr)
		}

		defer func() { _ = os.RemoveAll(scratch) }()

		target = filepath.Join(scratch, name)
	} else {
		out.File = filepath.Join(target, template.FileName)
	}

	if err = writeTemplate(target, res.YAML); err != nil {
		return contract.TemplateDraft{}, err
	}

	report, err := template.Validate(target, c.kinds())
	if err != nil {
		return contract.TemplateDraft{}, err
	}

	out.Problems = report.Problems
	step := contract.DraftStep{Status: contract.DraftCertain, Text: "lo template validate: no problems"}

	if len(report.Problems) > 0 {
		step = contract.DraftStep{
			Status: contract.DraftGuess,
			Text:   fmt.Sprintf("lo template validate: %d problems", len(report.Problems)),
		}
	}

	out.Steps = append(out.Steps, step)

	if req.Progress != nil {
		req.Progress(step)
	}

	return out, nil
}

// draftTarget is the directory the template called name is written to: in the first template directory, refused
// when a template of that name exists there and req does not force it, or exists in another template directory.
func (c *Core) draftTarget(name string, req draftRequest) (string, error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return "", contract.Errorf(contract.Invalid, "%q is not a template name", name)
	}

	if len(c.settings.Templates) == 0 {
		return "", contract.Errorf(contract.Invalid, "no template directory in the settings (templates:)")
	}

	for i, dir := range c.settings.Templates {
		file := filepath.Join(dir, name, template.FileName)

		_, err := os.Stat(file)

		switch {
		case errors.Is(err, fs.ErrNotExist) || req.DryRun:
		case err != nil:
			return "", fmt.Errorf("look for template %s: %w", name, err)
		case i > 0:
			return "", contract.Errorf(contract.Conflict, "template %q already exists in %s; pick another --name",
				name, dir)
		case !req.Force:
			return "", contract.Errorf(contract.Conflict, "%s already exists; --force replaces it", file)
		}
	}

	return filepath.Join(c.settings.Templates[0], name), nil
}

func writeTemplate(dir string, src []byte) error {
	if err := os.MkdirAll(dir, templateDirMode); err != nil {
		return fmt.Errorf("make the template directory: %w", err)
	}

	if err := os.WriteFile(filepath.Join(dir, template.FileName), src, templateFileMode); err != nil {
		return fmt.Errorf("write the template: %w", err)
	}

	return nil
}
