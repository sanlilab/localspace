// Package kernel is the center every localspace module plugs into. It owns the command tree and the dependency
// injector (github.com/samber/do) through which modules provide and invoke each other's services; services are
// built lazily, so a command builds only what it uses, and are shut down after it. It holds no business logic.
package kernel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
)

// Options configure a kernel.
type Options struct {
	// Version is the release version set at build time; empty falls back to what the Go toolchain recorded.
	Version string
	// Stdin, Stdout and Stderr default to the process's own.
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// After, when set, runs once a command has succeeded, such as to tell that a newer release is out.
	After func(ctx context.Context, done Done)
}

// Done is a command that succeeded.
type Done struct {
	Command *cobra.Command
	// JSON says --json was set: the output is for a program, which a message would spoil.
	JSON    bool
	Version VersionInfo
}

// Kernel holds the registered modules, the injector and the command tree.
type Kernel struct {
	opts     Options
	injector *do.RootScope
	modules  []*registered
	own      []*cobra.Command // the kernel's commands
	root     *cobra.Command
	asJSON   bool // --json, parsed by root

	mu       sync.Mutex
	services map[string]string // service name → module that provided it
	current  string            // module registering right now
}

type registered struct {
	name string
	reg  *Registrar
}

// New registers modules and builds the command tree. It refuses a module registered twice, a service provided
// twice and a command claimed twice, before any command can run.
func New(opts Options, modules ...Module) (*Kernel, error) {
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}

	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}

	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}

	k := &Kernel{opts: opts, services: map[string]string{}}
	k.injector = do.NewWithOpts(&do.InjectorOpts{
		HookAfterRegistration: []func(*do.Scope, string){k.recordService},
	})

	k.current = kernelOwner
	do.ProvideNamedValue(k.injector, VersionService, buildVersion(opts.Version))
	k.current = ""

	k.own = []*cobra.Command{k.versionCommand(), k.moduleCommand(), k.doctorCommand()}

	if err := k.register(modules); err != nil {
		return nil, err
	}

	if err := k.buildCommands(); err != nil {
		return nil, err
	}

	return k, nil
}

// Run executes the command line args and returns the process exit code: 1 when a command ran and failed, 2 when the
// command line itself was wrong (unknown command or flag, wrong arguments), as Unix tools do. An error is printed as
// one line on stderr and, with --json, also as {"error": {"code", "message"}} on stdout, the code coming from an
// error that has an ErrorCode method, such as the core's; a failed result that was already printed (a [Failer]) is
// not repeated.
func (k *Kernel) Run(ctx context.Context, args []string) int {
	k.root.SetArgs(args)

	cmd, err := k.root.ExecuteContextC(ctx)
	if cmd != nil && cmd.Name() == cobra.ShellCompRequestCmd {
		// cobra adds its completion command as it runs, so withShutdown never saw it. The shell reads only the
		// candidates, so a failed shutdown is not reported.
		_ = k.shutdown(context.WithoutCancel(ctx))
	}

	if err == nil {
		if k.opts.After != nil && cmd != nil {
			k.opts.After(ctx, Done{Command: cmd, JSON: k.asJSON, Version: buildVersion(k.opts.Version)})
		}

		return 0
	}

	if exit, ok := errors.AsType[*ExitError](err); ok {
		return exit.Code
	}

	_, _ = fmt.Fprintf(k.opts.Stderr, "lo: %v\n", err)

	if _, printed := errors.AsType[reported](err); k.asJSON && !printed {
		_ = writeJSON(k.opts.Stdout, errorBody{Error: newErrorInfo(err)})
	}

	if _, ran := errors.AsType[runError](err); ran {
		return 1
	}

	return exitUsage
}

// Root is the command tree, every module's commands included, for tools that read it, such as the generator of
// the command reference. Run it with [Kernel.Run].
func (k *Kernel) Root() *cobra.Command {
	return k.root
}

// ExitError ends a command with a command's own exit code, such as `lo exec`'s, and prints nothing.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

// exitUsage is the exit code of a wrong command line.
const exitUsage = 2

// runError marks an error returned by a command's run, as opposed to cobra refusing the command line before it.
type runError struct{ error }

func (r runError) Unwrap() error { return r.error }

type errorBody struct {
	Error errorInfo `json:"error"`
}

type errorInfo struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

func newErrorInfo(err error) errorInfo {
	info := errorInfo{Message: err.Error()}

	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) {
		info.Code = coded.ErrorCode()
	}

	return info
}

func (k *Kernel) register(modules []Module) error {
	seen := map[string]bool{}

	for _, m := range modules {
		name := m.Name()
		if seen[name] {
			return fmt.Errorf("module %s is registered twice", name)
		}

		seen[name] = true

		reg := &Registrar{injector: k.injector, claimed: k.claimed()}
		if err := k.registerOne(m, reg); err != nil {
			return err
		}

		k.modules = append(k.modules, &registered{name: name, reg: reg})
	}

	return nil
}

// registerOne runs m.Register, turning the injector's panic on a service provided twice into an error.
func (k *Kernel) registerOne(m Module, reg *Registrar) (err error) {
	k.current = m.Name()

	defer func() {
		k.current = ""

		if r := recover(); r != nil {
			err = fmt.Errorf("module %s: register: %v", m.Name(), r)
		}
	}()

	if regErr := m.Register(reg); regErr != nil {
		return fmt.Errorf("module %s: register: %w", m.Name(), regErr)
	}

	return nil
}

func (k *Kernel) recordService(_ *do.Scope, service string) {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.services[service] = k.current
}

// shutdown shuts down every service the command built, dependents first.
func (k *Kernel) shutdown(ctx context.Context) error {
	report := k.injector.ShutdownWithContext(ctx)
	if report.Succeed {
		return nil
	}

	return errors.New(report.Error())
}

// withShutdown makes c, and every subcommand, shut down the services it built after running, even when it fails
// or ctx is cancelled.
func (k *Kernel) withShutdown(c *cobra.Command) {
	if run := runFunc(c); run != nil {
		c.Run = nil
		c.RunE = func(cmd *cobra.Command, args []string) error {
			err := errors.Join(run(cmd, args), k.shutdown(context.WithoutCancel(cmd.Context())))
			if err != nil {
				return runError{err}
			}

			return nil
		}
	}

	for _, sub := range c.Commands() {
		k.withShutdown(sub)
	}
}

func runFunc(c *cobra.Command) func(*cobra.Command, []string) error {
	switch {
	case c.RunE != nil:
		return c.RunE
	case c.Run != nil:
		run := c.Run

		return func(cmd *cobra.Command, args []string) error {
			run(cmd, args)

			return nil
		}
	default:
		return nil
	}
}
