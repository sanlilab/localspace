package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/docker/go-units"
	"github.com/samber/do/v2"
	"github.com/samber/lo"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// commands are the core's commands, each calling the core it invokes from i.
func commands(i do.Injector) []*cobra.Command {
	return []*cobra.Command{
		templateCommand(i), newCommand(i), lsCommand(i), rmCommand(i), envCommand(i), secretCommand(i),
		upCommand(i), downCommand(i), stopCommand(i), logsCommand(i), dbCommand(i), execCommand(i), openCommand(i),
		proxyCommand(i), sharedCommand(i), setCommand(i), checkoutCommand(i), skillCommand(), statsCommand(i),
		runsCommand(i), commitsCommand(i), commitCommand(i), restartCommand(i), editCommand(i), editorsCommand(i),
		graphCommand(i), superviseCommand(i), diffCommand(i), snapshotCommand(i), restoreCommand(i),
		settingsCommand(i), aboutCommand(i), selfUpdateCommand(i), setupCmd(i), initCommand(i), profilesCommand(i),
	}
}

func invoke(i do.Injector) (contract.Core, error) {
	return do.InvokeNamed[contract.Core](i, contract.CoreService)
}

// withCore is a command's [kernel.Handle] function that gets the core invoked from i.
func withCore[T any](
	i do.Injector,
	fn func(cmd *cobra.Command, c contract.Core, args []string) (T, error),
) func(*cobra.Command, []string) (T, error) {
	return func(cmd *cobra.Command, args []string) (T, error) {
		c, err := invoke(i)
		if err != nil {
			var zero T

			return zero, err
		}

		return fn(cmd, c, args)
	}
}

// listOrOne is the RunE of a command that lists all T, or prints in full the one that its argument names. The value is a
// list in both cases.
func listOrOne[T any](
	i do.Injector,
	all func(c contract.Core, ctx context.Context) ([]T, error),
	one func(c contract.Core, ctx context.Context, name string) (T, error),
	writeAll func(w io.Writer, list []T) error,
	writeOne func(w io.Writer, v T) error,
) func(*cobra.Command, []string) error {
	var named bool

	return kernel.Handle(
		withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) ([]T, error) {
			if named = len(args) > 0; !named {
				return all(c, cmd.Context())
			}

			v, err := one(c, cmd.Context(), args[0])

			return []T{v}, err
		}),
		func(w io.Writer, list []T) error {
			if named {
				return writeOne(w, list[0])
			}

			return writeAll(w, list)
		},
	)
}

// runCore is a command's RunE that gets the core invoked from i.
func runCore(
	i do.Injector,
	fn func(cmd *cobra.Command, c contract.Core, args []string) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		c, err := invoke(i)
		if err != nil {
			return err
		}

		return fn(cmd, c, args)
	}
}

func envCommand(i do.Injector) *cobra.Command {
	var reveal bool

	cmd := &cobra.Command{
		Use:               "env <workspace> <service>",
		ValidArgsFunction: completeArgs(i, servicesIn),
		Short:             "Print the resolved env of a service and mask the secrets",
		Args:              cobra.ExactArgs(2), //nolint:mnd // workspace and service
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) ([]contract.EnvVar, error) {
				return c.Env(cmd.Context(), args[0], args[1], reveal)
			}),
			func(w io.Writer, vars []contract.EnvVar) error {
				for _, v := range vars {
					if _, err := fmt.Fprintf(w, "%s=%s\n", v.Name, v.Value); err != nil {
						return err
					}
				}

				return nil
			},
		),
	}

	cmd.Flags().BoolVar(&reveal, "reveal", false, "print secret values")

	return cmd
}

// secretSet is what `lo secret set` reports.
type secretSet struct {
	Path string `json:"path"`
}

func secretCommand(i do.Injector) *cobra.Command {
	parent := &cobra.Command{Use: "secret", Short: "Store the values behind ${secret:...} references"}
	parent.AddCommand(&cobra.Command{
		Use:   "set <path>",
		Short: "Store a secret read from stdin",
		Args:  cobra.ExactArgs(1),
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (secretSet, error) {
				value, err := io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return secretSet{}, fmt.Errorf("read the secret from stdin: %w", err)
				}

				return secretSet{Path: args[0]},
					c.SetSecret(cmd.Context(), args[0], strings.TrimSuffix(string(value), "\n"))
			}),
			func(w io.Writer, s secretSet) error {
				_, err := fmt.Fprintf(w, "stored secret %s\n", s.Path)

				return err
			},
		),
	}, &cobra.Command{
		Use:   "ls",
		Short: "List stored secrets",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, _ []string) ([]string, error) {
				return c.Secrets(cmd.Context())
			}),
			func(w io.Writer, paths []string) error {
				for _, p := range paths {
					_, _ = fmt.Fprintln(w, p)
				}

				return nil
			},
		),
	}, secretCheckCommand(i))

	return parent
}

func templateCommand(i do.Injector) *cobra.Command {
	// searched is the template directories lo template ls looked in when it found no template.
	var searched []string

	parent := &cobra.Command{Use: "template", Short: "Work with templates"}
	parent.AddCommand(&cobra.Command{
		Use:   "ls",
		Short: "List the templates in all template directories",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, _ []string) ([]contract.TemplateSummary, error) {
				list, err := c.Templates(cmd.Context())
				if err != nil || len(list) > 0 {
					return list, err
				}

				// The text output tells where to add one; the JSON stays the empty list.
				settings, err := config.LiveOf(i)
				if err != nil {
					return list, err
				}

				searched = settings.Get().Templates

				return list, nil
			}),
			func(w io.Writer, list []contract.TemplateSummary) error {
				if len(list) == 0 {
					return writeNoTemplates(w, searched)
				}

				tw := kernel.Table(w)
				_, _ = fmt.Fprintln(tw, "TEMPLATE\tSERVICES\tRESOURCES\tPROBLEMS\tAVG MEMORY\tAVG DISK\tDIRECTORY")

				for _, t := range list {
					memory, disk := "-", "-"
					if u := t.Usage; u != nil {
						memory, disk = sizeOrDash(u.Memory), sizeOrDash(u.Disk)
					}

					_, _ = fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%s\t%s\t%s\n", t.Name, len(t.Services), len(t.Resources),
						t.Problems, memory, disk, t.Dir)
				}

				return tw.Flush()
			},
		),
	})
	parent.AddCommand(&cobra.Command{
		Use:               "validate <template|path>",
		ValidArgsFunction: completeOne(completeTemplates(i)),
		Short:             "Check a template, or a repository's .localspace.yaml, without starting anything",
		Long: "Check a template's fields, values and references without starting anything. The argument is a " +
			"template's name, or a path: the .localspace.yaml of a repository, or a directory of its git worktree. " +
			"lo checks a path in worktree mode, the way lo up checks it in that worktree.",
		Args: cobra.ExactArgs(1),
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.TemplateReport, error) {
				if isPath(args[0]) {
					return c.ValidateRepoFile(cmd.Context(), args[0])
				}

				return c.ValidateTemplate(cmd.Context(), args[0])
			}),
			writeTemplateReport,
		),
	})
	parent.AddCommand(templateBranchesCommand(i))

	return parent
}

func templateBranchesCommand(i do.Injector) *cobra.Command {
	var match string

	cmd := &cobra.Command{
		Use:               "branches <template>",
		ValidArgsFunction: completeOne(completeTemplates(i)),
		Short:             "List the branches of each repo and the branch that lo new takes",
		Args:              cobra.ExactArgs(1),
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) ([]contract.RepoBranches, error) {
				return c.TemplateBranches(cmd.Context(), args[0], match)
			}),
			func(w io.Writer, list []contract.RepoBranches) error {
				tw := kernel.Table(w)
				_, _ = fmt.Fprintln(tw, "REPO\tSERVICES\tTAKES\tBRANCHES")

				for _, b := range list {
					takes := b.Default
					if b.Problem != "" {
						takes = b.Problem
					}

					_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", b.Repo, strings.Join(b.Services, ","), takes,
						strings.Join(b.Branches, " "))
				}

				return tw.Flush()
			},
		),
	}

	cmd.Flags().StringVar(&match, "match", "", "the `word` to give to lo new --match")

	return cmd
}

// writeNoTemplates tells where a template goes when none is in the template directories dirs.
func writeNoTemplates(w io.Writer, dirs []string) error {
	if len(dirs) == 0 {
		_, err := fmt.Fprintln(w, "no templates: settings list no template directory (templates: in config.yaml)")

		return err
	}

	for _, dir := range dirs {
		if _, err := fmt.Fprintf(w, "no templates in %s; add %s\n", dir,
			filepath.Join(dir, "<name>", contract.TemplateFileName)); err != nil {
			return err
		}
	}

	return nil
}

// isPath is whether arg names a file or a directory rather than a template: a template's name has no separator and
// is not . or ..
func isPath(arg string) bool {
	return strings.ContainsAny(arg, `/\`) || arg == "." || arg == ".." || strings.HasSuffix(arg, ".yaml") ||
		strings.HasSuffix(arg, ".yml")
}

// writeTemplateReport prints one problem per line as file:line:column: message, the form editors jump to.
func writeTemplateReport(w io.Writer, r contract.TemplateReport) error {
	if len(r.Problems) == 0 {
		_, err := fmt.Fprintf(w, "%s: template %s is valid\n", r.File, r.Template)

		return err
	}

	for _, p := range r.Problems {
		if _, err := fmt.Fprintf(w, "%s: %s\n", p.At(r.File), p.Message); err != nil {
			return err
		}
	}

	return nil
}

// newFlags are the flags and pairs that describe a new workspace.
type newFlags struct {
	req                   contract.NewRequest
	isolation, env, attrs []string
	deps                  depsFlags
	// profile names a profile in place of a template, and up starts what lo new makes.
	profile string
	up      bool
}

// newPairs is how the usage of a command writes the pairs of [newFlags].
const newPairs = "[service=ref|repo=ref|service=<path>|service=remote:<name>|service=<url>|part=workspace:<name> ...]"

func (f *newFlags) register(cmd *cobra.Command, i do.Injector) {
	cmd.Flags().StringVar(&f.req.Template, "template", "", "the template the workspace copies")
	_ = cmd.RegisterFlagCompletionFunc("template", completeTemplates(i))
	cmd.Flags().StringSliceVar(&f.req.Services, "service", nil,
		"get only these `service`s of the template and their repos, repeatable. They run on this machine, also when "+
			"the template gives them a default remote (lo up --service adds another one later)")
	f.deps.register(cmd)
	cmd.Flags().StringVar(&f.req.Match, "match", "",
		"take the one branch of each repo that has this `word` in its name. With --template, the word is also the context")
	cmd.Flags().StringVar(&f.req.Context, "context", "",
		"the development `name` of the workspace, such as a ticket key, for external sources that match a context")
	cmd.Flags().StringArrayVar(&f.isolation, "isolation", nil, "resource=instance|database, repeatable")
	cmd.Flags().StringSliceVar(&f.req.Share, "share", nil, "services that use a shared instance")
	cmd.Flags().StringSliceVar(&f.req.Own, "own", nil,
		"services that the template shares but this workspace runs itself")
	cmd.Flags().StringArrayVar(&f.env, "env", nil, "service.KEY=value that replaces the template's value, repeatable")
	cmd.Flags().StringArrayVar(&f.attrs, "attr", nil,
		"unit.attribute=value for the remote of a service or resource, repeatable")
}

// request is the request that the flags and pairs, the arguments service=ref, make.
func (f *newFlags) request(pairs []string) (contract.NewRequest, error) {
	req := f.req

	var err error
	if req.Picks, err = parsePairs(pairs, "service=ref"); err != nil {
		return req, err
	}

	if req.Isolation, err = parseIsolation(f.isolation); err != nil {
		return req, err
	}

	if req.Env, err = parseDotted(f.env, "--env", "service.KEY=value"); err != nil {
		return req, err
	}

	if req.Attrs, err = parseDotted(f.attrs, "--attr", "unit.attribute=value"); err != nil {
		return req, err
	}

	req.Deps, err = f.deps.choice()

	return req, err
}

func newCommand(i do.Injector) *cobra.Command {
	var (
		flags       newFlags
		yes, dryRun bool
	)

	create, plan := createNew(i, &flags, &yes), planNew(i, &flags, &yes)

	cmd := &cobra.Command{
		Use:   "new <workspace> --template <template>|--profile <profile> " + newPairs,
		Short: "Resolve a workspace's sources and resources and record it",
		Long: "Resolve a workspace's sources and resources and record it. With --profile, make a workspace of each " +
			"template of the profile, or none of them. With --template, --dry-run shows what lo new and lo up would " +
			"do with the same flags, and creates nothing: the repos to clone, the services and resources that start or " +
			"run on a remote, and the programs, secrets and variables that they need. Show what is missing on this " +
			"machine. A dry run does not need the name of the workspace. It does not clone, fetch or start anything. " +
			"It asks each origin for its branches. It prints the paths of secrets and never their values. In its " +
			"JSON, ready is true when there is no problem.",
		Args:              newArgs(&flags, &dryRun),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRun {
				return plan(cmd, args)
			}

			return create(cmd, args)
		},
	}

	flags.register(cmd, i)
	cmd.Flags().StringVar(&flags.profile, "profile", "",
		"make a workspace of each template that has services in this `profile`, with those services and what they "+
			"need. The name of the workspace is their context. lo profiles lists the profiles")
	_ = cmd.RegisterFlagCompletionFunc("profile", completeProfiles(i))
	cmd.Flags().BoolVar(&flags.up, "up", false, "start what the command makes, as lo up does")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false,
		"add the domains of the template that this machine does not answer, with no prompt. With --up, also start "+
			"when this machine has less free memory or disk than the workspace uses on average")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false,
		"show what the workspace needs, what is missing and what would start, and create nothing")
	cmd.MarkFlagsOneRequired("template", "profile")
	cmd.MarkFlagsMutuallyExclusive("template", "profile")
	cmd.MarkFlagsMutuallyExclusive("dry-run", "profile")

	return cmd
}

// createNew is `lo new` without --dry-run.
func createNew(i do.Injector, flags *newFlags, yes *bool) func(*cobra.Command, []string) error {
	return kernel.Handle(
		withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (any, error) {
			req, err := flags.request(args[1:])
			if err != nil {
				return nil, err
			}

			req.Name, req.AllowDomains = args[0], *yes
			ask := func(err error) error { return lift(cmd, err, &req.AllowDomains, &req.Deps) }
			up := contract.UpRequest{Anyway: *yes, AllowDomains: *yes}

			if cmd.Flags().Changed("profile") {
				made, newErr := asking(func() ([]contract.Workspace, error) {
					return c.NewFromProfile(cmd.Context(), flags.profile, req)
				}, ask)
				writeWarnings(cmd.ErrOrStderr(), withoutMatch(req.Match, sourcesOf(made)))

				if newErr != nil || !flags.up {
					return made, newErr
				}

				return startNew(func() (started, error) { return startContext(cmd, c, req.Name, up) },
					"lo up --context "+req.Name, made...)
			}

			made, err := asking(func() (contract.Workspace, error) { return c.New(cmd.Context(), req) }, ask)
			writeWarnings(cmd.ErrOrStderr(), withoutMatch(req.Match, made.Sources))

			if err != nil || !flags.up {
				return made, err
			}

			up.Name = req.Name

			return startNew(func() (contract.UpResult, error) { return start(cmd, c, up) }, "lo up "+req.Name, made)
		}),
		func(w io.Writer, result any) error {
			if err := writeResult(w, result); err != nil {
				return err
			}

			if made, ok := result.([]contract.Workspace); ok {
				_, _ = fmt.Fprintf(w, "\nlo up --context %s starts them\n", made[0].Context)
			}

			return nil
		},
	)
}

func lsCommand(i do.Injector) *cobra.Command {
	var absent bool

	writeOne := func(w io.Writer, ws contract.Workspace) error {
		if absent {
			return writeAbsent(w, ws)
		}

		return writeWorkspace(w, ws)
	}

	cmd := &cobra.Command{
		Use:               "ls [<workspace>]",
		ValidArgsFunction: completeArgs(i),
		Short:             "List workspaces, or show the sources, services and resources of one",
		Args:              cobra.MaximumNArgs(1),
		PreRunE: func(_ *cobra.Command, args []string) error {
			if absent && len(args) == 0 {
				return contract.Errorf(contract.Invalid, "--absent needs a workspace: lo ls <workspace> --absent")
			}

			return nil
		},
		RunE: listOrOne(i, contract.Core.List, contract.Core.Get, writeList, writeOne),
	}

	cmd.Flags().BoolVar(&absent, "absent", false,
		"list only the services of the template that the workspace does not have, one on each line")

	return cmd
}

// writeAbsent prints the names of the services that ws does not have, so that a pipe can read them.
func writeAbsent(w io.Writer, ws contract.Workspace) error {
	for _, name := range ws.Absent {
		if _, err := fmt.Fprintln(w, name); err != nil {
			return err
		}
	}

	return nil
}

// maxNames is how many services a line names. A longer list is a number: a workspace can have a few of the hundreds of
// services of its template.
const maxNames = 10

// namesOrCount is names as a line shows them: each one, or how many they are and what more says.
func namesOrCount(names []string, more string) string {
	if len(names) <= maxNames {
		return strings.Join(names, ", ")
	}

	return fmt.Sprintf("%d services%s", len(names), more)
}

// writeList prints the workspaces in a table, with how many of their services run and what needs attention.
func writeList(w io.Writer, list []contract.Workspace) error {
	tw := kernel.Table(w)
	_, _ = fmt.Fprintln(tw, "NAME\tTEMPLATE\tCONTEXT\tSTATUS\tSERVICES")

	for _, ws := range list {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", ws.Name, ws.Template, cmp.Or(ws.Context, "-"), ws.Status,
			servicesCell(ws))
	}

	return tw.Flush()
}

// servicesCell says how many services of ws run, and how many are unhealthy, remote or need a restart.
func servicesCell(ws contract.Workspace) string {
	running, remotes, unhealthy, restart := 0, 0, 0, ""

	for _, s := range ws.Services {
		if s.Status == contract.UnitRunning {
			running++
		}

		if s.Health == contract.HealthUnhealthy {
			unhealthy++
		}

		if s.Remote != nil {
			remotes++
		}

		if s.NextURL != "" {
			restart = " (restart for new URLs)"
		}
	}

	if remotes > 0 {
		restart = fmt.Sprintf(", %d remote", remotes) + restart
	}

	if unhealthy > 0 {
		restart = fmt.Sprintf(", %d unhealthy", unhealthy) + restart
	}

	return fmt.Sprintf("%d/%d running%s", running, len(ws.Services)-remotes, restart)
}

func rmCommand(i do.Injector) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:               "rm <workspace>",
		ValidArgsFunction: completeArgs(i),
		Short:             "Stop a workspace, drop its resources, remove its owned worktrees and forget it",
		Args:              cobra.ExactArgs(1),
		RunE: kernel.Handle(
			withCore(i, func(cmd *cobra.Command, c contract.Core, args []string) (contract.Removal, error) {
				return c.Remove(cmd.Context(), args[0], force)
			}),
			func(w io.Writer, r contract.Removal) error {
				_, err := fmt.Fprintf(w, "removed %s\n", r.Workspace)

				for _, wt := range r.RemovedWorktrees {
					_, _ = fmt.Fprintf(w, "  worktree %s\n", wt)
				}

				for _, res := range r.DroppedResources {
					_, _ = fmt.Fprintf(w, "  resource %s\n", res)
				}

				writeKept(w, r.KeptWorktrees)

				return err
			},
		),
	}

	cmd.Flags().BoolVar(&force, "force", false, "remove owned worktrees even with uncommitted or unpushed work")

	return cmd
}

// writeKept says of each worktree that a removal left on the disk who uses it.
func writeKept(w io.Writer, kept []contract.KeptWorktree) {
	writeWarnings(w, lo.Map(kept, func(k contract.KeptWorktree, _ int) string { return k.String() }))
}

// writeWarnings prints each warning of a result on its own line.
func writeWarnings(w io.Writer, warnings []string) {
	for _, warning := range warnings {
		_, _ = fmt.Fprintf(w, "warning: %s\n", warning)
	}
}

// writeWorkspace prints a workspace's sources, services and resources, and what it does not have of its template.
func writeWorkspace(w io.Writer, ws contract.Workspace) error {
	tw := kernel.Table(w)
	_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", ws.Name, ws.Template, ws.Status)

	if ws.Context != "" {
		_, _ = fmt.Fprintf(tw, "  context %s\n", ws.Context)
	}

	for _, s := range ws.Sources {
		where := s.Path
		if where == "" {
			where = string(s.Location)
		}

		_, _ = fmt.Fprintf(tw, "  source %s\t%s\t%s\t%s\n", s.Repo, s.Ref, s.ChosenBy, where)
	}

	for _, s := range ws.Services {
		run, addr := serviceCells(s)
		_, _ = fmt.Fprintf(tw, "  service %s\t%s\t%s\t%s\n", s.Name, run, statusCell(s), addr)
	}

	for _, r := range ws.Resources {
		addr := ""
		if r.HostPort > 0 {
			addr = fmt.Sprintf("127.0.0.1:%d", r.HostPort)
		}

		kind := r.Kind + " " + string(r.Isolation)
		if r.Remote != nil {
			kind, addr = r.Kind, describeRemote(*r.Remote)
		}

		_, _ = fmt.Fprintf(tw, "  resource %s\t%s\t%s\t%s\n", r.Name, kind, r.Status, addr)
	}

	for _, r := range ws.External {
		via := "-"
		if r.Workspace != "" {
			via = r.Workspace + "/" + r.Service
		}

		cell := describeRemote(contract.RemoteUnit{URL: r.URL, Problem: r.Problem})
		if r.Pick != "" {
			cell = strings.TrimSpace(cell + " (set to " + r.Pick + ")")
		}

		_, _ = fmt.Fprintf(tw, "  external %s\t%s\t%s\t%s\n", r.Name, via, r.Status, cell)
	}

	if err := tw.Flush(); err != nil || len(ws.Absent) == 0 {
		return err
	}

	_, err := fmt.Fprintf(w, "  not added: %s\n", namesOrCount(ws.Absent, " (lo ls "+ws.Name+" --absent)"))

	return err
}

// statusCell is a service's status as a table cell shows it, with its health, and how often lo started it again.
func statusCell(s contract.ServiceState) string {
	out := s.Status

	switch s.Health {
	case contract.HealthHealthy:
		out += " (healthy)"
	case contract.HealthUnhealthy:
		out += " (unhealthy: " + s.HealthReason + ")"
	}

	if s.Restarts > 0 {
		out += fmt.Sprintf(", restarted %d×", s.Restarts)
	}

	return out
}

// serviceCells are how a service's run and address read in a table: its port or public URL, what a restart changes,
// its shared instance, or its remote.
func serviceCells(s contract.ServiceState) (string, string) {
	if s.Remote != nil {
		return "-", describeRemote(*s.Remote)
	}

	addr := s.PublicURL
	if addr == "" && s.HostPort > 0 {
		addr = fmt.Sprintf("127.0.0.1:%d", s.HostPort)
	}

	if s.NextURL != "" {
		addr += " (restart for " + s.NextURL + ")"
	}

	if len(s.Aliases) > 0 {
		addr += " also " + strings.Join(s.Aliases, ", ")
	}

	if s.Shared != "" {
		addr = "shared " + s.Shared
	}

	if len(s.Changes) > 0 {
		addr += " (restart for " + contract.ChangedFields(s.Changes) + ")"
	}

	return string(s.Run) + limitsText(s.Limits), addr
}

// limitsText is the limits of a service as its run cell adds them: " (512MiB max, 1.5 CPUs max)".
func limitsText(l *contract.Limits) string {
	if l == nil {
		return ""
	}

	var parts []string

	if l.Memory > 0 {
		parts = append(parts, units.BytesSize(float64(l.Memory))+" max")
	}

	if l.CPUs > 0 {
		parts = append(parts, strconv.FormatFloat(l.CPUs, 'f', -1, 64)+" CPUs max")
	}

	return " (" + strings.Join(parts, ", ") + ")"
}

// describeRemote is a remote as a table cell shows it: the remote of the template or the URL entered, the URL, and why
// it does not answer.
func describeRemote(r contract.RemoteUnit) string {
	out := r.URL
	if r.Name != "" {
		out = r.Label() + " " + r.URL
	}

	if r.Problem != "" {
		out += " (" + r.Problem + ")"
	}

	return out
}

// parsePairs reads key=value arguments.
func parsePairs(args []string, form string) (map[string]string, error) {
	out := map[string]string{}

	for _, a := range args {
		k, v, ok := strings.Cut(a, "=")
		if !ok || k == "" || v == "" {
			return nil, contract.Errorf(contract.Invalid, "%q is not %s", a, form)
		}

		out[k] = v
	}

	return out, nil
}

func parseIsolation(args []string) (map[string]contract.Isolation, error) {
	pairs, err := parsePairs(args, "resource=instance|database")
	if err != nil {
		return nil, err
	}

	return lo.MapValues(pairs, func(v, _ string) contract.Isolation { return contract.Isolation(v) }), nil
}

// parseDotted reads the arguments of flag, each a unit.key=value, into unit → key → value; form is how an
// argument is written, for the error.
func parseDotted(args []string, flag, form string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}

	for _, a := range args {
		k, v, ok := strings.Cut(a, "=")
		unit, key, dotted := strings.Cut(k, ".")

		if !ok || !dotted || unit == "" || key == "" {
			return nil, contract.Errorf(contract.Invalid, "%s %q is not %s", flag, a, form)
		}

		if out[unit] == nil {
			out[unit] = map[string]string{}
		}

		out[unit][key] = v
	}

	return out, nil
}

// sizeOrDash is n bytes for people, or - when nothing was measured.
func sizeOrDash(n uint64) string {
	if n == 0 {
		return "-"
	}

	return units.BytesSize(float64(n))
}
