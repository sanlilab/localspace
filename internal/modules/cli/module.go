// Package cli is lo's command line: the commands that reach the core through [contract.Core], as the ui module's
// API and the mcp module's tools do.
package cli

import "github.com/sanlilab/localspace/internal/kernel"

// Module registers the commands.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return "cli" }

// Register implements [kernel.Module].
func (Module) Register(r *kernel.Registrar) error {
	for _, c := range commands(r.Injector()) {
		r.Command(c)
	}

	return nil
}
