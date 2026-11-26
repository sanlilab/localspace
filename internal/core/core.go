// Package core is the orchestration module: it plans and applies workspaces from templates and keeps their state.
// It returns contract values only; the kernel's CLI and the ui module's API render them.
package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/template"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the core is provided under in the kernel's injector.
const ServiceName = "core"

// Module plugs the core into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides the core and adds its commands.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamed(r.Injector(), ServiceName, func(do.Injector) (contract.Core, error) {
		settings, err := config.Load()
		if err != nil {
			return nil, err
		}

		return New(settings.Templates), nil
	})

	r.Command(templateCommand(r.Injector()))

	return nil
}

// Core implements [contract.Core].
type Core struct {
	templateDirs []string
}

// New returns a core that finds templates in templateDirs.
func New(templateDirs []string) *Core {
	return &Core{templateDirs: templateDirs}
}

// ValidateTemplate implements [contract.Core].
func (c *Core) ValidateTemplate(_ context.Context, name string) (contract.TemplateReport, error) {
	dir, err := c.findTemplate(name)
	if err != nil {
		return contract.TemplateReport{}, err
	}

	return template.Validate(dir)
}

// findTemplate returns the directory of the template called name, refusing a name found in more than one template
// directory rather than picking one.
func (c *Core) findTemplate(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", contract.Errorf(contract.Invalid, "%q is not a template name", name)
	}

	var found []string

	for _, dir := range c.templateDirs {
		candidate := filepath.Join(dir, name)

		_, err := os.Stat(filepath.Join(candidate, template.FileName))

		switch {
		case err == nil:
			found = append(found, candidate)
		case !errors.Is(err, fs.ErrNotExist):
			return "", fmt.Errorf("look for template %s: %w", name, err)
		}
	}

	switch len(found) {
	case 0:
		return "", contract.Errorf(contract.NotFound, "no template %q in %s", name, strings.Join(c.templateDirs, ", "))
	case 1:
		return found[0], nil
	default:
		return "", contract.Errorf(contract.Conflict, "template %q is in both %s; rename one",
			name, strings.Join(found, " and "))
	}
}
