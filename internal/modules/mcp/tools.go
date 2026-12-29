package mcp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/guide"
)

const (
	// defaultTail is how many of a kept run's last lines a call returns when it names no count.
	defaultTail = 200
	// defaultUnitTail is how many of each unit's last lines logs returns when it names no count.
	defaultUnitTail = 50
	// defaultCommits is how many commits `commits` returns when it names no count.
	defaultCommits = 10
	// outputLimit is how much of each of a command's stdout and stderr `exec` returns: its end, where test runners
	// summarize.
	outputLimit = 32 << 10
)

type workspaceArg struct {
	Workspace string `json:"workspace" jsonschema:"the workspace's name"`
}

// findArg names a workspace, or a directory in a git worktree whose workspace it is (worktree mode).
type findArg struct {
	Workspace string `json:"workspace,omitempty" jsonschema:"the workspace's name; omit it to give dir instead"`
	Dir       string `json:"dir,omitempty"       jsonschema:"a directory in a git worktree of a repository with .localspace.yaml, for the workspace named after its branch"`
}

// servicesArg is findArg and the services to act on.
type servicesArg struct {
	findArg

	Services []string `json:"services,omitempty" jsonschema:"only these services, and what they need; all when empty"`
}

// placeArg is servicesArg, or a development context in place of a workspace.
type placeArg struct {
	servicesArg

	Context string `json:"context,omitempty" jsonschema:"every workspace of this development context, in place of workspace, dir and services; the answer is a list"`
}

type upArg struct {
	placeArg

	Deps contract.Deps `json:"deps,omitempty" jsonschema:"for a service that services adds to the workspace and that needs others: with adds them, without goes on without them"`

	Anyway bool `json:"anyway,omitempty" jsonschema:"start although this machine has less free memory or disk than the workspace uses on average; only after the user agreed"`
}

type downArg struct {
	placeArg

	Force bool `json:"force,omitempty" jsonschema:"stop it although a running service of another workspace uses it; only after the user agreed"`
}

// validateArg names a template, or a directory with a repository's .localspace.yaml, to check; neither lists them.
type validateArg struct {
	Template string `json:"template,omitempty" jsonschema:"a template's name, to check it"`
	Dir      string `json:"dir,omitempty"      jsonschema:"a git worktree of a repository with .localspace.yaml, or the file itself, to check it as lo up would there"`
}

// profileArg names a profile; none lists them.
type profileArg struct {
	Profile string `json:"profile,omitempty" jsonschema:"a profile's name, to see also what its services need"`
}

type workspacesArg struct {
	findArg

	Stats     bool `json:"stats,omitempty"     jsonschema:"the CPU and memory the running units use now, of this workspace or all"`
	Snapshots bool `json:"snapshots,omitempty" jsonschema:"the snapshots of this workspace or all, newest first, with the resources each holds"`
}

// hostsArg is findArg and whether a checkout moves only the aliases.
type hostsArg struct {
	findArg

	Hosts bool `json:"hosts,omitempty" jsonschema:"move only the template's aliases (fixed host names), not its ports"`
}

type checkoutArg struct {
	hostsArg

	Release bool `json:"release,omitempty" jsonschema:"stop binding the template's ports to the workspace that has them; needs no workspace"`
}

// guideTopic is a topic of the guide: "" to use localspace, or one of [guide.Topics].
type guideTopic string

type guideArg struct {
	Topic guideTopic `json:"topic,omitempty" jsonschema:"template: how to write a template; omit it for how to use localspace"`
}

// planArg describes a new workspace.
type planArg struct {
	Template string            `json:"template"           jsonschema:"the template it comes from"`
	Services []string          `json:"services,omitempty" jsonschema:"only these services of the template and their repositories, which run on this machine also when the template gives them a default remote; all when empty; up adds another one later"`
	Deps     contract.Deps     `json:"deps,omitempty"     jsonschema:"for services that the selected ones need: with adds them, without goes on without them; omit it to be told which they are, or with a profile to add them"`
	Picks    map[string]string `json:"picks,omitempty"    jsonschema:"a branch or a checkout path per service or repository, or remote:<name> or a URL for a service or resource that runs elsewhere; for an external part also workspace:<name> or auto; the template's default for the rest"`
	// Attrs are attributes of the remotes that picks choose, by service or resource.
	Attrs     map[string]map[string]string  `json:"attrs,omitempty"     jsonschema:"attributes for the remote of a service or resource, by name: {booking: {api_key: ...}}; a value can be \"${secret:path}\""`
	Match     string                        `json:"match,omitempty"     jsonschema:"take the one branch of each repository that has this word in its name; without a profile, the word is also the context"`
	Context   string                        `json:"context,omitempty"   jsonschema:"the development context of the workspace, such as a ticket key: external sources with context: same pair it with workspaces of the same context"`
	Env       map[string]map[string]string  `json:"env,omitempty"       jsonschema:"variables per service that replace the template's: {web: {LOG_LEVEL: debug}}"`
	Share     []string                      `json:"share,omitempty"     jsonschema:"services that use a shared instance"`
	Own       []string                      `json:"own,omitempty"       jsonschema:"services that the template shares but this workspace runs itself"`
	Isolation map[string]contract.Isolation `json:"isolation,omitempty" jsonschema:"per resource: instance (its own server) or database (its own database on a shared server)"`
}

type newArg struct {
	planArg

	Name string `json:"name" jsonschema:"the new workspace's name; with profile, the context of the workspaces and the start of their names"`
	// Template hides the one of planArg, which has no profile in its place.
	Template string `json:"template,omitempty" jsonschema:"the template it comes from; give it or profile"`
	Profile  string `json:"profile,omitempty"  jsonschema:"in place of template, services and context: makes a workspace of each template that has services in this profile, with those services and what they need; the answer is a list"`
}

func (a planArg) request(name string) contract.NewRequest {
	return contract.NewRequest{
		Name: name, Template: a.Template, Picks: a.Picks, Attrs: a.Attrs, Match: a.Match, Context: a.Context,
		Env: a.Env, Services: a.Services, Deps: a.Deps, Share: a.Share, Own: a.Own, Isolation: a.Isolation,
	}
}

type setArg struct {
	Workspace string            `json:"workspace"       jsonschema:"the workspace's name"`
	Picks     map[string]string `json:"picks,omitempty" jsonschema:"a branch or a checkout path per service or repository to switch, or remote:<name> or a URL to run a service or resource on a remote; for an external part also workspace:<name>, or auto to go back to the order of its sources"`
	// Attrs are attributes of the remotes that picks choose, by service or resource.
	Attrs map[string]map[string]string `json:"attrs,omitempty" jsonschema:"attributes for the remote of a service or resource, by name: {booking: {api_key: ...}}; a value can be \"${secret:path}\""`
	Deps  contract.Deps                `json:"deps,omitempty"  jsonschema:"for services that a service picks adds to the workspace needs: with adds them, without goes on without them"`
	// Context is the new development context; an empty string clears it.
	Context *string `json:"context,omitempty" jsonschema:"set the development context of the workspace, such as a ticket key; an empty string clears it"`
}

type logsArg struct {
	Workspace string   `json:"workspace"       jsonschema:"the workspace's name"`
	Units     []string `json:"units,omitempty" jsonschema:"services and resources to read; all when empty; exactly one with runs or run"`
	Tail      int      `json:"tail,omitempty"  jsonschema:"how many last lines to return; 50 per unit, 200 for a run, when 0"`
	Runs      bool     `json:"runs,omitempty"  jsonschema:"list the unit's earlier runs instead"`
	Run       string   `json:"run,omitempty"   jsonschema:"read the log of this earlier run of the unit"`
}

type execArg struct {
	Workspace string   `json:"workspace" jsonschema:"the workspace's name"`
	Service   string   `json:"service"   jsonschema:"the service's name"`
	Command   []string `json:"command"   jsonschema:"the program and its arguments, not run through a shell"`
}

type execResult struct {
	ExitCode int    `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
}

type commitsArg struct {
	Workspace string `json:"workspace"       jsonschema:"the workspace's name"`
	Service   string `json:"service"         jsonschema:"the service's name"`
	Limit     int    `json:"limit,omitempty" jsonschema:"how many of the latest commits; 10 when 0"`
}

type resourceArg struct {
	Workspace string `json:"workspace"          jsonschema:"the workspace's name"`
	Resource  string `json:"resource"           jsonschema:"the resource's name, such as a database"`
	Snapshot  string `json:"snapshot,omitempty" jsonschema:"restore the resource from this snapshot instead of its seed; the services that use it stop and start again"`
}

// snapshotArg names the workspace to save, and what to call the snapshot.
type snapshotArg struct {
	findArg

	Name      string   `json:"name,omitempty"      jsonschema:"the snapshot's name; the time when empty"`
	Resources []string `json:"resources,omitempty" jsonschema:"only these resources; all when empty"`
}

const newPlanDescription = "What new_workspace and up would need and do with the same arguments, changing nothing: the repositories to " +
	"clone, the services and resources that would start or run elsewhere, and the programs, secret paths " +
	"and variables they need, each ok or missing. ready says whether problems is empty. Show problems to the " +
	"user before new_workspace."

// builtins are lo's own tools: what the agent skill (`lo skill`) does with the CLI. Reads that return the same kind of
// answer share a tool; a read never shares one with a change, so a client can let reads through unasked.
func builtins(i do.Injector) []contract.Tool {
	return []contract.Tool{
		tool(i, "workspaces", contract.ToolReads,
			"List every workspace: status, sources (each with the path it runs from), services (with hostPort and "+
				"publicUrl), resources and external. With workspace or dir: that one workspace. With stats: the CPU "+
				"(percent of one core) and memory (bytes) the running units use now.",
			workspaces),
		tool(i, "templates", contract.ToolReads,
			"List the templates workspaces are created from. With template, or dir (a repository's "+
				".localspace.yaml): check it without starting anything; problems are in the report.",
			templates),
		tool(i, "profiles", contract.ToolReads,
			"List the profiles, which new_workspace takes in place of a template: each is a set of services for one "+
				"job, of one or more templates; all says that a whole template is in it. "+
				"With profile: also the services and resources that those need, and the remote that each is on.",
			profiles),
		tool(i, "guide", contract.ToolReads,
			"The guide to localspace for agents, in Markdown: read it before you use localspace, and the template "+
				"topic before you write a template.",
			readGuide),
		tool(i, "new_workspace_plan", contract.ToolReads, newPlanDescription, newWorkspacePlan),
		tool(i, "new_workspace", contract.ToolChanges,
			"Create a workspace from a template, with a branch or checkout per service, or a remote for a service or "+
				"resource that runs elsewhere; starts nothing (call up).",
			newWorkspace),
		tool(i, "up", contract.ToolChanges,
			"Start a workspace, or some of its services, and wait until each is ready. A git worktree's workspace "+
				"(dir) is created first when new. Units that failed are in failed; read their logs. When this "+
				"machine has less free memory or disk than the workspace uses on average, it refuses: ask the user "+
				"whether to start anyway.",
			up),
		tool(i, "down", contract.ToolChanges,
			"Stop a workspace's services, all or some; keeps worktrees, data and ports.", down),
		tool(i, "restart", contract.ToolChanges, "Stop and start a workspace's services again, all or some.", restart),
		tool(i, "set", contract.ToolChanges,
			"Switch services or repositories of a workspace to other branches or checkouts, or a service or resource "+
				"to a remote, keeping its data, and restart what ran from them. Refuses while a worktree it would "+
				"replace holds unsaved work.",
			func(ctx context.Context, c contract.Core, a setArg) (contract.SetResult, error) {
				res, err := c.Set(ctx, contract.SetRequest{
					Name: a.Workspace, Picks: a.Picks, Attrs: a.Attrs, Context: a.Context, Deps: a.Deps,
				})

				return res, askUserDeps(err)
			}),
		tool(i, "remove_workspace", contract.ToolDestroys,
			"Stop a workspace, drop its resources and worktrees and forget it. Refuses, removing nothing, while a "+
				"worktree it created holds uncommitted or unpushed work: commit and push, then call it again. "+
				"A worktree that others use stays: keptWorktrees lists it.",
			func(ctx context.Context, c contract.Core, a workspaceArg) (contract.Removal, error) {
				return c.Remove(ctx, a.Workspace, false)
			}),
		tool(i, "service", contract.ToolReads,
			"One service of a workspace: its resolved env (secret values masked) and its source (branch, checkout "+
				"path, unsaved work and latest commits).",
			serviceInfo),
		tool(i, "logs", contract.ToolReads,
			"The last lines of each of a workspace's services and resources, unit by unit. With runs and one unit: "+
				"the logs of its earlier runs, kept each time it started again; with run: one of them, to see why it "+
				"crashed.",
			logs),
		// Any command can run in the service, deleting included.
		tool(i, "exec", contract.ToolDestroys,
			"Run a command in a service's directory with its env, or inside its container, such as its tests. "+
				"Returns the exit code and the end of stdout and stderr.",
			execTool),
		tool(i, "checkout_plan", contract.ToolReads,
			"What checkout of a workspace would do, changing nothing: the ports it would take on this machine and "+
				"from which workspace (from), those a program localspace did not start holds (busyBy, which refuse "+
				"it), those skipped and those it would free, and the aliases (fixed host names) it would point at "+
				"the workspace and take from which workspace. With hosts: the aliases only. Show it to the user "+
				"before checkout.",
			func(ctx context.Context, c contract.Core, a hostsArg) (contract.CheckoutPlan, error) {
				return atWorkspace(
					ctx,
					c,
					a.findArg,
					false,
					func(ctx context.Context, name string) (contract.CheckoutPlan, error) {
						return c.CheckoutPlan(ctx, name, a.Hosts)
					},
				)
			}),
		tool(i, "checkout", contract.ToolChanges,
			"Bind the template's own ports (such as 3000 or 5432) on this machine to a workspace, taking them from "+
				"the workspace that had them, which stops reaching them: for apps with hard-coded ports or OAuth "+
				"callback URLs. Also point the template's aliases (fixed host names such as sso.acme.com) at the "+
				"workspace's services, taking them from the workspace that had them, which keeps running. Call "+
				"checkout_plan first. With hosts: move only the aliases. With release: stop binding the ports, free "+
				"the aliases, and return what it freed.",
			checkout),
		tool(i, "db_reset", contract.ToolDestroys,
			"Re-create a workspace's resource, such as a database, from its seed; its data is lost. With snapshot: "+
				"restore the resource from that snapshot instead, which also replaces its data.",
			dbReset),
		tool(i, "snapshot", contract.ToolChanges, snapshotDescription, snapshot),
	}
}

// workspaces lists every workspace, gets the one a names, or reports what running units use.
func workspaces(ctx context.Context, c contract.Core, a workspacesArg) (any, error) {
	switch {
	case a.Stats:
		return stats(ctx, c, a.findArg)
	case a.Snapshots && a.Workspace == "" && a.Dir == "":
		return c.Snapshots(ctx, "")
	case a.Snapshots:
		return atWorkspace(ctx, c, a.findArg, false, c.Snapshots)
	case a.Workspace == "" && a.Dir == "":
		return c.List(ctx)
	default:
		return atWorkspace(ctx, c, a.findArg, false, c.Get)
	}
}

const snapshotDescription = "Save the data of a workspace's resources, such as its databases, under a name. The resources " +
	"must run. A resource of a kind that cannot be saved is listed as skipped. List snapshots with workspaces; " +
	"restore one with db_reset."

// snapshot saves the data of the resources of the workspace a names.
func snapshot(ctx context.Context, c contract.Core, a snapshotArg) (contract.Snapshot, error) {
	return atWorkspace(ctx, c, a.findArg, false, func(ctx context.Context, name string) (contract.Snapshot, error) {
		return c.Snapshot(ctx, contract.SnapshotRequest{Workspace: name, Name: a.Name, Resources: a.Resources})
	})
}

// dbReset re-creates a resource from its seed, or restores it from the snapshot a names.
func dbReset(ctx context.Context, c contract.Core, a resourceArg) (contract.ResourceState, error) {
	if a.Snapshot == "" {
		return c.DBReset(ctx, a.Workspace, a.Resource)
	}

	if _, err := c.Restore(ctx, contract.RestoreRequest{
		Workspace: a.Workspace, Name: a.Snapshot, Resources: []string{a.Resource},
	}); err != nil {
		return contract.ResourceState{}, err
	}

	ws, err := c.Get(ctx, a.Workspace)
	if err != nil {
		return contract.ResourceState{}, err
	}

	for _, r := range ws.Resources {
		if r.Name == a.Resource {
			return r, nil
		}
	}

	return contract.ResourceState{}, contract.Errorf(
		contract.NotFound,
		"workspace %s has no resource %s",
		a.Workspace,
		a.Resource,
	)
}

// templates lists the templates, or checks the one a names.
func templates(ctx context.Context, c contract.Core, a validateArg) (any, error) {
	switch {
	case a.Template != "" && a.Dir != "":
		return nil, contract.Errorf(contract.Invalid, "give a template or a dir, not both")
	case a.Dir != "":
		return c.ValidateRepoFile(ctx, a.Dir)
	case a.Template != "":
		return c.ValidateTemplate(ctx, a.Template)
	default:
		return c.Templates(ctx)
	}
}

// profiles lists the profiles, or tells all that the one a names brings.
func profiles(ctx context.Context, c contract.Core, a profileArg) (any, error) {
	if a.Profile == "" {
		return c.Profiles(ctx)
	}

	return c.Profile(ctx, a.Profile)
}

// serviceResult is what `service` returns.
type serviceResult struct {
	Env    []contract.EnvVar      `json:"env"`
	Source contract.SourceHistory `json:"source"`
}

func serviceInfo(ctx context.Context, c contract.Core, a commitsArg) (serviceResult, error) {
	vars, err := c.Env(ctx, a.Workspace, a.Service, false)
	if err != nil {
		return serviceResult{}, err
	}

	src, err := c.ServiceSource(ctx, a.Workspace, a.Service, cmpOr(a.Limit, defaultCommits))

	return serviceResult{Env: vars, Source: src}, err
}

func checkout(ctx context.Context, c contract.Core, a checkoutArg) (any, error) {
	if a.Release {
		return c.ReleaseCheckout(ctx)
	}

	return atWorkspace(
		ctx,
		c,
		a.findArg,
		false,
		func(ctx context.Context, name string) (contract.CheckoutResult, error) {
			return c.Checkout(ctx, name, a.Hosts)
		},
	)
}

// atPlace runs every on the development context a names, or else one on its workspace, as [atWorkspace] does.
func atPlace[R any](
	ctx context.Context,
	c contract.Core,
	a placeArg,
	create bool,
	one func(ctx context.Context, name string) (R, error),
	every func(ctx context.Context) ([]R, error),
) (any, error) {
	if a.Context == "" {
		return atWorkspace(ctx, c, a.findArg, create, one)
	}

	if a.Workspace != "" || a.Dir != "" || len(a.Services) > 0 {
		return nil, contract.Errorf(contract.Invalid,
			"a context stands for all its workspaces: give no workspace, dir or services with it")
	}

	return every(ctx)
}

// atWorkspace runs call on the workspace a names, or on the one of the git worktree a.Dir is in, recorded first
// with create.
func atWorkspace[R any](
	ctx context.Context,
	c contract.Core,
	a findArg,
	create bool,
	call func(ctx context.Context, name string) (R, error),
) (R, error) {
	var err error

	name := a.Workspace

	switch {
	case name != "":
	case a.Dir != "":
		name, err = c.WorkspaceAt(ctx, a.Dir, create)
	default:
		err = contract.Errorf(contract.Invalid, "name a workspace or a dir")
	}

	if err != nil {
		var none R

		return none, err
	}

	return call(ctx, name)
}

func readGuide(_ context.Context, _ contract.Core, a guideArg) (markdown, error) {
	text, err := guide.Get(string(a.Topic))

	return markdown(text), err
}

func newWorkspace(ctx context.Context, c contract.Core, a newArg) (any, error) {
	r := a.request(a.Name)
	r.Template = a.Template

	if a.Profile != "" {
		list, err := c.NewFromProfile(ctx, a.Profile, r)

		return list, askUserDomains(err)
	}

	if a.Template == "" {
		return nil, contract.Errorf(contract.Invalid,
			"give a template or a profile; templates and profiles list them")
	}

	ws, err := c.New(ctx, r)

	return ws, askUserDeps(askUserDomains(err))
}

func newWorkspacePlan(ctx context.Context, c contract.Core, a planArg) (contract.Plan, error) {
	return c.Plan(ctx, a.request(""))
}

func up(ctx context.Context, c contract.Core, a upArg) (any, error) {
	r := contract.UpRequest{Services: a.Services, Deps: a.Deps, Anyway: a.Anyway, Progress: upProgress(ctx)}

	res, err := atPlace(ctx, c, a.placeArg, true, func(ctx context.Context, name string) (contract.UpResult, error) {
		r.Name = name

		return c.Up(ctx, r)
	}, func(ctx context.Context) ([]contract.UpResult, error) { return c.UpContext(ctx, a.Context, r) })
	if short, ok := errors.AsType[*contract.ShortError](err); ok {
		return res, contract.Errorf(contract.Conflict,
			"%s. Ask the user whether to start it anyway, and only if they agree call up again with anyway: true",
			short.Need.Reason)
	}

	return res, askUserDeps(askUserDomains(err))
}

// askUserDomains turns the refusal of a template's unapproved domains into one that tells the agent to ask the user.
// No tool approves a domain: it changes how names resolve on this machine, which is the user's to decide.
func askUserDomains(err error) error {
	d, ok := errors.AsType[*contract.DomainsError](err)
	if !ok {
		return err
	}

	list := strings.Join(d.Domains, " and ")

	return contract.Errorf(contract.Conflict,
		"template %s wants localspace to answer %s on this machine. Ask the user whether to add it. "+
			"Do not add it yourself: the user adds it with lo proxy dns add %s, or in the dashboard, and then you call again",
		d.Template, list, strings.Join(d.Domains, " "))
}

// askUserDeps turns the refusal of a selection whose services need others into one that names the two answers.
func askUserDeps(err error) error {
	needs, ok := errors.AsType[*contract.NeedsError](err)
	if !ok {
		return err
	}

	return contract.Errorf(contract.Conflict,
		"%s, which the workspace does not have. Call again with deps: with to add %s, or deps: without to go on "+
			"without; ask the user when the task does not say which",
		needs.Reason(), strings.Join(needs.Add, " and "))
}

func down(ctx context.Context, c contract.Core, a downArg) (any, error) {
	return atPlace(ctx, c, a.placeArg, false, func(ctx context.Context, name string) (contract.Workspace, error) {
		return c.Down(ctx, name, a.Services, a.Force)
	}, func(ctx context.Context) ([]contract.Workspace, error) { return c.DownContext(ctx, a.Context, a.Force) })
}

func restart(ctx context.Context, c contract.Core, a servicesArg) (contract.UpResult, error) {
	return atWorkspace(ctx, c, a.findArg, false, func(ctx context.Context, name string) (contract.UpResult, error) {
		return c.Restart(ctx, contract.UpRequest{Name: name, Services: a.Services, Progress: upProgress(ctx)})
	})
}

// upProgress tells each event of an up or a restart as a step, as `lo up` prints it on stderr.
func upProgress(ctx context.Context) func(contract.Event) {
	p := report(ctx)

	return func(ev contract.Event) { p(strings.Join([]string{ev.Type, ev.Unit, ev.Message}, " ")) }
}

func logs(ctx context.Context, c contract.Core, a logsArg) (any, error) {
	if !a.Runs && a.Run == "" {
		t := newTail(cmpOr(a.Tail, defaultUnitTail))
		err := c.Logs(ctx, a.Workspace, a.Units, false, t.add)

		return t.lines(), err
	}

	if len(a.Units) != 1 {
		return nil, contract.Errorf(contract.Invalid, "runs and run read one unit: give exactly one in units")
	}

	if a.Run == "" {
		return c.LogRuns(ctx, a.Workspace, a.Units[0])
	}

	t := newTail(cmpOr(a.Tail, defaultTail))
	err := c.LogRun(ctx, a.Workspace, a.Units[0], a.Run, t.add)

	return t.lines(), err
}

func execTool(ctx context.Context, c contract.Core, a execArg) (execResult, error) {
	if len(a.Command) == 0 {
		return execResult{}, contract.Errorf(contract.Invalid, "command is empty")
	}

	stdout, stderr := &limited{max: outputLimit}, &limited{max: outputLimit}

	code, err := c.Exec(ctx, a.Workspace, a.Service, a.Command, contract.Stdio{
		In: strings.NewReader(""), Out: stdout, Err: stderr,
	})

	return execResult{ExitCode: code, Stdout: stdout.String(), Stderr: stderr.String()}, err
}

func stats(ctx context.Context, c contract.Core, a findArg) (contract.Usage, error) {
	u, err := c.Usage(ctx)
	if err != nil || (a.Workspace == "" && a.Dir == "") {
		return u, err
	}

	ws, err := atWorkspace(ctx, c, a, false, c.Get)
	if err != nil {
		return contract.Usage{}, err
	}

	u.Units = slices.DeleteFunc(u.Units, func(unit contract.UnitUsage) bool { return unit.Owner != ws.ID })

	return u, nil
}

// tail keeps the last max lines of each unit, without color codes: one unit writing a lot leaves the others' lines
// in. The units keep the order they first wrote in.
type tail struct {
	max   int
	order []string
	units map[string][]contract.LogLine
}

func newTail(maxLines int) *tail {
	return &tail{max: maxLines, units: map[string][]contract.LogLine{}}
}

func (t *tail) add(l contract.LogLine) error {
	l.Line = ansi.Strip(l.Line)

	buf, seen := t.units[l.Unit]
	if !seen {
		t.order = append(t.order, l.Unit)
	}

	buf = append(buf, l)
	if len(buf) >= 2*t.max {
		buf = append(buf[:0], buf[len(buf)-t.max:]...)
	}

	t.units[l.Unit] = buf

	return nil
}

func (t *tail) lines() []contract.LogLine {
	out := []contract.LogLine{}

	for _, u := range t.order {
		buf := t.units[u]
		out = append(out, buf[max(0, len(buf)-t.max):]...)
	}

	return out
}

// limited keeps the last max bytes written to it.
type limited struct {
	max     int
	buf     []byte
	dropped int
}

func (l *limited) Write(p []byte) (int, error) {
	l.buf = append(l.buf, p...)

	if len(l.buf) > 2*l.max {
		cut := len(l.buf) - l.max
		l.dropped += cut
		l.buf = append(l.buf[:0], l.buf[cut:]...)
	}

	return len(p), nil
}

// String is the kept output without color codes, saying how much of its start was cut.
func (l *limited) String() string {
	b, dropped := l.buf, l.dropped
	if len(b) > l.max {
		dropped += len(b) - l.max
		b = b[len(b)-l.max:]
	}

	text := ansi.Strip(string(bytes.ToValidUTF8(b, nil)))
	if dropped > 0 {
		return fmt.Sprintf("[first %d bytes cut]\n%s", dropped, text)
	}

	return text
}

// cmpOr is n, or fallback when n is not positive.
func cmpOr(n, fallback int) int {
	if n > 0 {
		return n
	}

	return fallback
}
