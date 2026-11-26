package kernel

import (
	"context"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
)

// Module is a part of localspace compiled into the binary. It provides services to other modules through the
// kernel's dependency injector and may add commands to the CLI. Modules never import each other: they invoke each
// other's services by name.
type Module interface {
	// Name identifies the module, such as "core" or "engine.docker".
	Name() string
	// Register declares the module's services, commands and doctor checks. It runs for every module on every
	// boot, so it must not do I/O: services are provided lazily and built the first time a command invokes them.
	// The one exception is pluginhost, which must read the installed plugins' descriptions to declare their
	// providers and commands before the command line is parsed; it caches them so a boot launches no plugin.
	Register(r *Registrar) error
}

// CheckFunc reports a problem for `lo doctor`; nil means the check passed.
type CheckFunc func(ctx context.Context, i do.Injector) error

// Registrar collects what one module declares while it registers.
type Registrar struct {
	module   string
	injector do.Injector
	commands []*cobra.Command
	checks   []check
}

type check struct {
	name string
	run  CheckFunc
}

// Injector is where the module provides its services, with do.ProvideNamed and do.LazyNamed, and where its
// commands invoke the services they need. Services that implement a Shutdown method are shut down after every
// command, dependents first.
func (r *Registrar) Injector() do.Injector {
	return r.injector
}

// Command adds a top-level command, with its subcommands, to the CLI.
func (r *Registrar) Command(c *cobra.Command) {
	r.commands = append(r.commands, c)
}

// Check adds a check that `lo doctor` runs.
func (r *Registrar) Check(name string, run CheckFunc) {
	r.checks = append(r.checks, check{name: name, run: run})
}
