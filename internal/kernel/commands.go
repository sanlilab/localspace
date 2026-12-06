package kernel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/samber/do/v2"
	"github.com/samber/lo"
	"github.com/spf13/cobra"
)

const (
	jsonFlag    = "json"
	kernelOwner = "kernel"
	tabPadding  = 2
)

// Table is a writer that aligns w's tab-separated columns the way every lo table does; Flush it when done.
func Table(w io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(w, 0, 0, tabPadding, ' ', 0)
}

// Failer is a result that can be a failure although it was produced, such as a validation report or doctor's checks:
// the kernel prints it, then exits non-zero with its Failure.
type Failer interface {
	Failure() error
}

// reported marks an error whose result was already printed, so that --json output stays one JSON document.
type reported struct{ error }

func (r reported) Unwrap() error { return r.error }

// Handle turns fn, which returns data, into a command's RunE. Commands never format their results themselves: the
// kernel prints what fn returns, as JSON with --json and through text otherwise, and prints errors the same way
// (see Kernel.Run). The ui module's API returns the same values, so the CLI and the API cannot drift apart. A result
// that is a [Failer] is printed and then fails the command.
func Handle[T any](
	fn func(cmd *cobra.Command, args []string) (T, error),
	text func(w io.Writer, v T) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		v, err := fn(cmd, args)
		if err != nil {
			return err
		}

		if printErr := printResult(cmd, v, func(w io.Writer) error { return text(w, v) }); printErr != nil {
			return printErr
		}

		if f, ok := any(v).(Failer); ok {
			if failure := f.Failure(); failure != nil {
				return reported{failure}
			}
		}

		return nil
	}
}

// printResult writes v as indented JSON when --json is set and calls text otherwise.
func printResult(cmd *cobra.Command, v any, text func(w io.Writer) error) error {
	return render(cmd, text, func(w io.Writer) error { return writeJSON(w, v) })
}

// Emit prints one item of a stream, such as a log line: as one line of compact JSON with --json (NDJSON), through
// text otherwise.
func Emit(cmd *cobra.Command, v any, text func(w io.Writer) error) error {
	return render(cmd, text, func(w io.Writer) error {
		if err := json.NewEncoder(w).Encode(v); err != nil {
			return fmt.Errorf("encode JSON: %w", err)
		}

		return nil
	})
}

// render prints to cmd's output through asJSON when --json is set, else through text.
func render(cmd *cobra.Command, text, asJSON func(w io.Writer) error) error {
	on, err := cmd.Flags().GetBool(jsonFlag)
	if err != nil {
		return fmt.Errorf("read --%s: %w", jsonFlag, err)
	}

	if on {
		return asJSON(cmd.OutOrStdout())
	}

	return text(cmd.OutOrStdout())
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")

	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}

	return nil
}

func (k *Kernel) buildCommands() error {
	k.root = &cobra.Command{
		Use:           "lo",
		Short:         "Isolated local environments for systems that span many repositories",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	k.root.SetIn(k.opts.Stdin)
	k.root.SetOut(k.opts.Stdout)
	k.root.SetErr(k.opts.Stderr)
	k.root.PersistentFlags().BoolVar(&k.asJSON, jsonFlag, false, "print results, and errors, as JSON")

	owners := map[string]string{}

	for _, c := range k.own {
		if err := claim(owners, c, kernelOwner); err != nil {
			return err
		}

		k.withShutdown(c)
		k.root.AddCommand(c)
	}

	for _, m := range k.modules {
		for _, c := range m.reg.commands {
			if err := claim(owners, c, m.name); err != nil {
				return err
			}

			k.withShutdown(c)
			k.root.AddCommand(c)
		}
	}

	// cobra adds help and completion when the first command runs; adding them now makes them part of the names.
	k.root.InitDefaultHelpCmd()
	k.root.InitDefaultCompletionCmd()

	names := Commands(lo.FlatMap(k.root.Commands(), func(c *cobra.Command, _ int) []string {
		return append([]string{c.Name()}, c.Aliases...)
	}))

	k.current = kernelOwner
	do.ProvideNamedValue(k.injector, CommandsService, names)
	k.current = ""

	return nil
}

// CommandsService is the injector name of lo's [Commands].
const CommandsService = "kernel.commands"

// Commands are the names and aliases of lo's top-level commands, which a plugin installed later may not take.
type Commands []string

// claimed are the top-level commands that lo has so far: the two that cobra adds to every command tree, the
// kernel's, and those of the modules registered until now.
func (k *Kernel) claimed() Commands {
	names := Commands{"help", "completion"}

	for _, c := range k.own {
		names = append(append(names, c.Name()), c.Aliases...)
	}

	for _, m := range k.modules {
		for _, c := range m.reg.commands {
			names = append(append(names, c.Name()), c.Aliases...)
		}
	}

	return names
}

// claim records owner for the command's name and aliases, refusing any already claimed.
func claim(owners map[string]string, c *cobra.Command, owner string) error {
	for _, name := range append([]string{c.Name()}, c.Aliases...) {
		if prev, ok := owners[name]; ok {
			return fmt.Errorf("command %q is added by both %s and %s", name, prev, owner)
		}

		owners[name] = owner
	}

	return nil
}

// VersionService is the injector name of this binary's [VersionInfo], which modules read to show or compare it.
const VersionService = "kernel.version"

// VersionInfo is what this binary is: its release version (or dev), commit, and the Go build it came from.
type VersionInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

func (k *Kernel) versionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version of lo",
		Args:  cobra.NoArgs,
		RunE: Handle(
			func(*cobra.Command, []string) (VersionInfo, error) { return buildVersion(k.opts.Version), nil },
			func(w io.Writer, info VersionInfo) error {
				line := "localspace " + info.Version
				if info.Commit != "" {
					line += " (" + info.Commit + ")"
				}

				_, err := fmt.Fprintf(w, "%s %s %s/%s\n", line, info.Go, info.OS, info.Arch)

				return err
			},
		),
	}
}

func buildVersion(version string) VersionInfo {
	info := VersionInfo{Version: version, Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH}

	if bi, ok := debug.ReadBuildInfo(); ok {
		if info.Version == "" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			info.Version = bi.Main.Version
		}

		dirty := false

		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				info.Commit = s.Value
			case "vcs.modified":
				dirty = s.Value == "true"
			}
		}

		if dirty && info.Commit != "" {
			info.Commit += "-dirty"
		}
	}

	if info.Version == "" {
		info.Version = "dev"
	}

	return info
}

type moduleInfo struct {
	Name     string   `json:"name"`
	Provides []string `json:"provides"`
	Commands []string `json:"commands"`
	Checks   []string `json:"checks"`
}

func (k *Kernel) moduleCommand() *cobra.Command {
	parent := &cobra.Command{Use: "module", Short: "Inspect the modules built into lo"}
	parent.AddCommand(&cobra.Command{
		Use:   "ls",
		Short: "List modules, the providers that they supply, and the commands and checks that they add",
		Args:  cobra.NoArgs,
		RunE: Handle(
			func(*cobra.Command, []string) ([]moduleInfo, error) { return k.moduleInfos(), nil },
			func(w io.Writer, infos []moduleInfo) error {
				tw := tabwriter.NewWriter(w, 0, 0, tabPadding, ' ', 0)
				_, _ = fmt.Fprintln(tw, "MODULE\tPROVIDES\tCOMMANDS\tCHECKS")

				for _, m := range infos {
					_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", m.Name,
						dash(m.Provides), dash(m.Commands), dash(m.Checks))
				}

				return tw.Flush()
			},
		),
	})

	return parent
}

func (k *Kernel) moduleInfos() []moduleInfo {
	byModule := map[string][]string{}

	for service, module := range k.services {
		byModule[module] = append(byModule[module], service)
	}

	infos := make([]moduleInfo, 0, len(k.modules))

	for _, m := range k.modules {
		info := moduleInfo{Name: m.name, Provides: slices.Sorted(slices.Values(byModule[m.name]))}
		if info.Provides == nil {
			info.Provides = []string{}
		}

		info.Commands = make([]string, 0, len(m.reg.commands))
		for _, c := range m.reg.commands {
			info.Commands = append(info.Commands, c.Name())
		}

		info.Checks = make([]string, 0, len(m.reg.checks))
		for _, c := range m.reg.checks {
			info.Checks = append(info.Checks, c.name)
		}

		infos = append(infos, info)
	}

	return infos
}

func dash(items []string) string {
	if len(items) == 0 {
		return "-"
	}

	return strings.Join(items, ", ")
}

type checkResult struct {
	Module string `json:"module"`
	Check  string `json:"check"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

// checkResults is doctor's report; any failed check fails the command after the report is printed.
type checkResults []checkResult

func (rs checkResults) Failure() error {
	failed := 0

	for _, r := range rs {
		if !r.OK {
			failed++
		}
	}

	if failed == 0 {
		return nil
	}

	return fmt.Errorf("%d of %d checks failed", failed, len(rs))
}

func (k *Kernel) doctorCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Run the checks of all modules",
		Args:  cobra.NoArgs,
		RunE: Handle(
			func(cmd *cobra.Command, _ []string) (checkResults, error) { return k.runChecks(cmd.Context()), nil },
			func(w io.Writer, results checkResults) error {
				for _, r := range results {
					if r.OK {
						_, _ = fmt.Fprintf(w, "ok    %s: %s\n", r.Module, r.Check)
					} else {
						_, _ = fmt.Fprintf(w, "FAIL  %s: %s: %s\n", r.Module, r.Check, r.Error)
					}
				}

				return nil
			},
		),
	}
}

// runChecks runs every module's checks in registration order. A check that fails to build a service it invokes
// fails like any other.
func (k *Kernel) runChecks(ctx context.Context) checkResults {
	results := checkResults{}

	for _, m := range k.modules {
		for _, c := range m.reg.checks {
			r := checkResult{Module: m.name, Check: c.name, OK: true}
			if err := c.run(ctx, k.injector); err != nil {
				r.OK = false
				r.Error = err.Error()
			}

			results = append(results, r)
		}
	}

	return results
}
