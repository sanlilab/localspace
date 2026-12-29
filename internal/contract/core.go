package contract

import (
	"context"
	"strings"
)

// CoreService is the injector name of the [Core] the core module provides.
const CoreService = "core"

// Core is the orchestration service. The CLI's commands and the ui module's API both call it and get the same
// values back.
type Core interface {
	// ValidateTemplate checks the named template statically, without starting anything. Problems in the template
	// are data in the report; the error is for a template that cannot be found or read.
	ValidateTemplate(ctx context.Context, name string) (TemplateReport, error)
	// ValidateRepoFile is ValidateTemplate for a repository's .localspace.yaml, checked in worktree mode as lo up in
	// that worktree would: path is the file, or a directory in a git worktree that holds it.
	ValidateRepoFile(ctx context.Context, path string) (TemplateReport, error)
	// TemplateBranches lists each repository's branches for the named template and what an empty choice takes with
	// match; it reads git as it is, without fetching.
	TemplateBranches(ctx context.Context, name, match string) ([]RepoBranches, error)
	// New resolves a workspace's sources and resources and records it, starting nothing. Unless r.AllowDomains is
	// set, it refuses with a [DomainsError] when the template has domains this machine has not approved.
	New(ctx context.Context, r NewRequest) (Workspace, error)
	// Profiles lists the profiles that the services of the templates are in, by name. It fails when it cannot read the
	// profiles of a template, as each of them can have services there.
	Profiles(ctx context.Context) ([]Profile, error)
	// Profile is the named profile with all that NewFromProfile brings of each template: also what its services need.
	Profile(ctx context.Context, name string) (Profile, error)
	// NewFromProfile makes a workspace of each template of the named profile, or none of them, with the services in the
	// profile on this machine and, unless r.Deps says to go on without, what those need. r.Name is their context, which
	// must have no workspace of these templates yet, and the start of their names when there is more than one:
	// shop-a-backend. What r says about a service, repository, resource or external part goes to the templates that it
	// fits: to those whose services in the profile use it, else to all that have it. One refusal names the domains of
	// all of them.
	NewFromProfile(ctx context.Context, profile string, r NewRequest) ([]Workspace, error)
	// Plan is what New of r and Up of its workspace would need and do, changing nothing: it asks origin for its
	// branches without fetching them. r.Name may be empty.
	Plan(ctx context.Context, r NewRequest) (Plan, error)
	// List returns every workspace.
	List(ctx context.Context) ([]Workspace, error)
	// Get returns the workspace called name.
	Get(ctx context.Context, name string) (Workspace, error)
	// Remove stops a workspace, drops its resources, removes its owned worktrees and forgets it. Without force it
	// refuses, removing nothing, while an owned worktree holds unsaved work.
	Remove(ctx context.Context, name string, force bool) (Removal, error)
	// Env is a service's resolved env, secret values masked unless reveal is set.
	Env(ctx context.Context, name, service string, reveal bool) ([]EnvVar, error)
	// SetSecret stores a secret in the store the machine settings name.
	SetSecret(ctx context.Context, path, value string) error
	// Secrets lists the paths of the stored secrets.
	Secrets(ctx context.Context) ([]string, error)
	// CheckSecrets says which secrets a workspace that New of r makes would read, and whether the secret store has
	// them, changing nothing. It asks no git remote and no remote of a service. r.Name may be empty.
	CheckSecrets(ctx context.Context, r NewRequest) (SecretCheck, error)
	// CheckRepoSecrets is CheckSecrets for the .localspace.yaml of the git worktree that dir is in, as lo up there
	// reads it: with the choices of its workspace when it has one. services are those to check, with what they need as
	// deps says; empty means all.
	CheckRepoSecrets(ctx context.Context, dir string, services []string, deps Deps) (SecretCheck, error)
	// Up materializes sources, allocates ports, provisions resources and starts services until they are ready.
	// Units that fail are listed in the result; the others keep running. Unless r.Anyway is set, it refuses with a
	// [ShortError], starting nothing, when the machine is short of memory or disk. Unless r.AllowDomains is set, it
	// refuses with a [DomainsError] when the template has domains this machine has not approved.
	Up(ctx context.Context, r UpRequest) (UpResult, error)
	// UpContext is Up of every workspace of a development context, one after the other: each after those whose services
	// its own read. It checks the start of each before it starts the first, and one refusal names the domains of all
	// of them, or the memory and disk that they take together. r names no workspace, service or variable.
	UpContext(ctx context.Context, devContext string, r UpRequest) ([]UpResult, error)
	// Down stops a workspace's units, all or the named services, and removes nothing. It refuses while a running
	// service of another workspace reaches one of them through an external part, unless force.
	Down(ctx context.Context, name string, services []string, force bool) (Workspace, error)
	// DownContext is Down of every workspace of a development context. Only the services of workspaces outside it that
	// reach one of them refuse it.
	DownContext(ctx context.Context, devContext string, force bool) ([]Workspace, error)
	// Restart stops and starts again r.Services of workspace r.Name, every unit when none are named, holding the
	// workspace throughout; the units it stops read restarting until they are ready again or fail.
	Restart(ctx context.Context, r UpRequest) (UpResult, error)
	// RestartChanged restarts the running services of workspace name that have Changes, and no others. A stopped one
	// stays stopped, also when a changed one depends on it. One that could not start again now keeps running, with a
	// warning.
	RestartChanged(ctx context.Context, name string, progress func(Event)) (UpResult, error)
	// RestartContext is Restart of every workspace of a development context, or with changed RestartChanged, one after
	// the other: each after those whose services its own read.
	RestartContext(ctx context.Context, devContext string, changed bool, progress func(Event)) ([]UpResult, error)
	// Logs sends the lines of units' logs to emit, all units when none are named; follow keeps reading.
	Logs(ctx context.Context, name string, units []string, follow bool, emit func(LogLine) error) error
	// WorkspaceAt is the worktree-mode workspace of the git worktree that dir is in, recorded first when create
	// is set and it does not exist yet.
	WorkspaceAt(ctx context.Context, dir string, create bool) (string, error)
	// DBReset re-creates a resource from its seed, losing its data.
	DBReset(ctx context.Context, name, resource string) (ResourceState, error)
	// Snapshot saves the data of a workspace's resources, all or r.Resources, under the name r.Name. A resource whose
	// kind cannot be snapshotted is listed as skipped. It refuses, saving nothing, when a resource it saves does not run.
	Snapshot(ctx context.Context, r SnapshotRequest) (Snapshot, error)
	// Snapshots lists the snapshots of a workspace, newest first; an empty workspace lists those of every workspace.
	Snapshots(ctx context.Context, workspace string) ([]Snapshot, error)
	// SnapshotRemove deletes the snapshot called name of a workspace.
	SnapshotRemove(ctx context.Context, workspace, name string) error
	// Restore replaces the data of a workspace's resources with a snapshot's. It stops the services that use them
	// first and starts them again after. The result lists what it restored and skipped.
	Restore(ctx context.Context, r RestoreRequest) (Snapshot, error)
	// DataSizes is how much data each resource of a workspace holds in its volumes; a resource whose data lives
	// elsewhere (a database on a server, a shared instance's) is left out.
	DataSizes(ctx context.Context, name string) ([]DataSize, error)
	// Exec runs argv in a service's directory with its env, or inside its container, and returns its exit code.
	Exec(ctx context.Context, name, service string, argv []string, stdio Stdio) (int, error)
	// Editors lists the apps on this machine that can open a service's directory, with the JetBrains IDE for its
	// framework suggested.
	Editors(ctx context.Context, name, service string) ([]Editor, error)
	// OpenIn opens a service's directory in the app called editor; an empty editor takes the suggested IDE.
	OpenIn(ctx context.Context, name, service, editor string) (OpenedIn, error)
	// OpenURL is the public URL of a workspace's service; an empty service means its only exposed one.
	OpenURL(ctx context.Context, name, service string) (string, error)
	// TrustCA exports the proxy's local CA and the command that trusts it.
	TrustCA(ctx context.Context) (CATrust, error)
	// CA is the proxy's local CA and whether this machine trusts it; nil before the proxy has made one.
	CA(ctx context.Context) (*CAStatus, error)
	// SharedList returns every shared instance and the workspaces using it.
	SharedList(ctx context.Context) ([]SharedInstance, error)
	// Graph is every workspace and shared instance with its services, resources and the references between them.
	Graph(ctx context.Context) (Graph, error)
	// Settings is the machine settings the settings page edits, with whether the domain's names reach this machine.
	Settings(ctx context.Context) (Settings, error)
	// SetProxy validates and saves the proxy settings, applies them (routes, the DNS server) and reports the
	// workspaces that must restart to get the new public URLs in their env.
	SetProxy(ctx context.Context, p ProxyConfig) (Settings, error)
	// RestartProxy removes the proxy's and the DNS server's containers and starts them again on the same ports, with
	// the routes of everything running now; with nothing exposed and no DNS server wanted, neither starts again.
	RestartProxy(ctx context.Context) (ProxyRestart, error)
	// DNS says whether names under the domains reach this machine, and the command that makes them.
	DNS(ctx context.Context) (DNSStatus, error)
	// AddDNSDomain adds a domain to the settings, for the DNS server to answer the names workspaces use under it. A
	// domain already there stays as it is. It writes no resolver file, which `lo proxy dns setup` does with sudo.
	AddDNSDomain(ctx context.Context, name string) (Settings, error)
	// RemoveDNSDomain takes a domain out of the settings; the resolver file, which only sudo removes, stays.
	RemoveDNSDomain(ctx context.Context, name string) (Settings, error)
	// About is this binary's version and where localspace keeps things; with check, it also asks for the newest
	// published release.
	About(ctx context.Context, check bool) (About, error)
	// SharedRemove stops a shared instance named <service>@<ref>, drops its resources and removes its owned
	// worktrees; it refuses while any workspace uses it.
	SharedRemove(ctx context.Context, name string, force bool) (Removal, error)
	// Set changes the sources of repos of a workspace, keeping its data, and restarts or rebuilds the services that
	// were running from them as each one's on_switch and rebuild_on say.
	Set(ctx context.Context, r SetRequest) (SetResult, error)
	// Checkout forwards the template's own ports to a workspace, taking them from the workspace that had them: one
	// workspace holds the checkout at a time. A port that several of its units listen on is skipped and reported.
	// It also points each alias of the template at the workspace's service, taking it from the workspace that had
	// it without stopping that one. With hostsOnly it moves only the aliases.
	Checkout(ctx context.Context, name string, hostsOnly bool) (CheckoutResult, error)
	// CheckoutPlan is what Checkout of workspace name would do, changing nothing, for the user to confirm first.
	CheckoutPlan(ctx context.Context, name string, hostsOnly bool) (CheckoutPlan, error)
	// Checkouts are the canonical ports forwarded now and the aliases pointed at a workspace, and where each goes.
	Checkouts(ctx context.Context) (Held, error)
	// ReleaseCheckout stops forwarding the canonical ports and frees the aliases, whichever workspace holds them,
	// and returns what it released.
	ReleaseCheckout(ctx context.Context) (Held, error)
	// Events returns up to limit events recorded after seq after, oldest first; a negative after means the newest
	// limit events.
	Events(ctx context.Context, after int64, limit int) ([]Event, error)
	// Templates lists every template in every template directory.
	Templates(ctx context.Context) ([]TemplateSummary, error)
	// Usage measures what every running unit, each engine and the machine use now; it takes about a second.
	Usage(ctx context.Context) (Usage, error)
	// RecordUsage records what the running workspaces use now, for their templates' averages: memory each time,
	// worktrees and volumes now and then. Long-running commands call it periodically; with recording off it does
	// nothing.
	RecordUsage(ctx context.Context) error
	// Supervise watches the running workspaces until ctx ends: it starts again a service whose template says
	// restart, and checks the health of a service whose template says health. Only one supervisor runs on a
	// machine: while another lo holds it, Supervise waits and takes over when that one stops.
	Supervise(ctx context.Context) error
	// Stop stops what lo runs for this home, removing nothing: the supervisor's login service until the next login,
	// every running workspace, the checkout's port forwards, the proxy and the DNS server. It goes on past a
	// workspace that fails to stop and returns every error; lo up starts what a workspace needs again.
	Stop(ctx context.Context) (Stopped, error)
	// SetUsage saves whether usage is recorded and returns the settings.
	SetUsage(ctx context.Context, u UsageConfig) (Settings, error)
	// SetNotify saves whether the supervisor shows desktop notifications and returns the settings.
	SetNotify(ctx context.Context, n NotifyConfig) (Settings, error)
	// SetContext saves the pattern that takes the development context of a worktree workspace from its branch and
	// returns the settings.
	SetContext(ctx context.Context, c ContextConfig) (Settings, error)
	// SetDirs saves where localspace clones repos given by URL and makes worktrees, and returns the settings. A
	// directory that is not absolute or under ~/ is Invalid.
	SetDirs(ctx context.Context, d DirsConfig) (Settings, error)
	// SetSupervisor installs the supervisor as a service of the user's login (launchd on macOS, a systemd user unit
	// on Linux), or removes it, and returns the settings. A machine that cannot refuses with Unavailable.
	SetSupervisor(ctx context.Context, s SupervisorConfig) (Settings, error)
	// LogRuns lists the kept logs of a unit's earlier runs, newest first.
	LogRuns(ctx context.Context, name, unit string) ([]LogRun, error)
	// LogRun sends the lines of one kept run.
	LogRun(ctx context.Context, name, unit, id string, emit func(LogLine) error) error
	// RemoveLogRuns deletes kept runs of a unit, every one when ids is empty, and returns how many it deleted.
	RemoveLogRuns(ctx context.Context, name, unit string, ids []string) (int, error)
	// ServiceSource is where a service's code comes from, the work there not saved elsewhere, and its last limit
	// commits.
	ServiceSource(ctx context.Context, name, service string, limit int) (SourceHistory, error)
	// ServiceCommit is one commit of a service's source: its message, the files it changed and its patch.
	ServiceCommit(ctx context.Context, name, service, sha string) (CommitDetail, error)
}

// CheckoutResult is the canonical ports and the aliases that reach a workspace after a checkout.
type CheckoutResult struct {
	Workspace string         `json:"workspace"`
	Ports     []CheckoutPort `json:"ports"`
	// Aliases are the fixed host names that now reach the workspace.
	Aliases []CheckoutAlias `json:"aliases"`
	// Skipped are the ports several units of the workspace listen on, which forward to none of them.
	Skipped []CheckoutConflict `json:"skipped,omitempty"`
}

// CheckoutPort is one canonical port and the unit it reaches.
type CheckoutPort struct {
	Port int    `json:"port"`
	Unit string `json:"unit"`
}

// CheckoutAlias is one alias of the template and the service it reaches.
type CheckoutAlias struct {
	Host    string `json:"host"`
	Service string `json:"service"`
}

// CheckoutConflict is a canonical port that several units listen on; a port forwards to one unit, so it forwards to
// none of them until the template gives them different ports.
type CheckoutConflict struct {
	Port  int      `json:"port"`
	Units []string `json:"units"`
}

// HeldPort is a canonical port a checkout forwards, and the unit of the workspace it reaches.
type HeldPort struct {
	Port      int    `json:"port"`
	Workspace string `json:"workspace"`
	Unit      string `json:"unit"`
}

// HeldAlias is an alias of a template, a fixed host name, and the service of the workspace it reaches.
type HeldAlias struct {
	Host      string `json:"host"`
	Workspace string `json:"workspace"`
	Service   string `json:"service"`
}

// Held is what checkouts hold on this machine: the canonical ports forwarded and the aliases pointed at a workspace.
type Held struct {
	Ports   []HeldPort  `json:"ports"`
	Aliases []HeldAlias `json:"aliases"`
}

// Empty reports whether nothing is held.
func (h Held) Empty() bool {
	return len(h.Ports) == 0 && len(h.Aliases) == 0
}

// CheckoutPlan is what a checkout would do: it takes ports and aliases on this machine, which may break what reaches
// them now.
type CheckoutPlan struct {
	Workspace string        `json:"workspace"`
	Ports     []PlannedPort `json:"ports"`
	// Aliases are the fixed host names that would reach the workspace.
	Aliases []PlannedAlias `json:"aliases"`
	// Skipped are the ports several units of the workspace listen on, which forward to none of them.
	Skipped []CheckoutConflict `json:"skipped,omitempty"`
	// Released are the ports an earlier checkout forwards that this one does not take, which it frees.
	Released []HeldPort `json:"released,omitempty"`
	// ReleasedAliases are the aliases an earlier checkout points at a workspace that this one does not take, which
	// it frees.
	ReleasedAliases []HeldAlias `json:"releasedAliases,omitempty"`
}

// PlannedAlias is one alias a checkout would point at a service of the workspace.
type PlannedAlias struct {
	Host    string `json:"host"`
	Service string `json:"service"`
	// From is where the alias goes now, which stops reaching it; nil when no workspace holds it.
	From *HeldAlias `json:"from,omitempty"`
}

// PlannedPort is one canonical port a checkout would forward to a unit of the workspace.
type PlannedPort struct {
	Port int    `json:"port"`
	Unit string `json:"unit"`
	// From is where the port goes now, through an earlier checkout, which stops reaching it; nil when unforwarded.
	From *HeldPort `json:"from,omitempty"`
	// BusyBy names the program localspace did not start that listens on the port, such as "postgres (pid 812)";
	// checkout refuses while one does, and never stops it.
	BusyBy string `json:"busyBy,omitempty"`
}

// Stopped is what [Core.Stop] stopped, and the dashboard that `lo stop` stopped first.
type Stopped struct {
	Dashboard  bool     `json:"dashboard"`
	Supervisor bool     `json:"supervisor"`
	Workspaces []string `json:"workspaces"`
	Checkout   Held     `json:"checkout"`
	Proxy      bool     `json:"proxy"`
	DNS        bool     `json:"dns"`
}

// ProxyRestart is what `lo proxy restart` left running.
type ProxyRestart struct {
	// Proxy is whether the proxy runs again; it does not when no running service is exposed.
	Proxy bool       `json:"proxy"`
	Ports ProxyPorts `json:"ports"`
	DNS   bool       `json:"dns"`
	// Notes say why a port differs from the settings, such as another program holding 443.
	Notes []string `json:"notes,omitempty"`
}

// SetRequest is `lo set`.
type SetRequest struct {
	Name string `json:"name"`
	// Picks map a service or repo to a branch or a checkout path, and a service or resource to its remote, as in
	// NewRequest.
	Picks map[string]string `json:"picks"`
	// Deps decides about the services that one Picks adds to the workspace needs and the workspace does not have.
	Deps Deps `json:"deps,omitempty"`
	// Attrs map a service or resource that runs elsewhere to attributes of its remote for this workspace, which
	// replace the template's.
	Attrs map[string]map[string]string `json:"attrs,omitempty"`
	// Force replaces an owned worktree even when it holds unsaved work.
	Force bool `json:"force"`
	// Context sets the development context of the workspace; an empty one clears it. Nil leaves it as it is.
	Context *string `json:"context,omitempty"`
}

// SetResult is the workspace after `lo set`, with warnings such as migrations that differ between the sources.
type SetResult struct {
	Workspace Workspace `json:"workspace"`
	Warnings  []string  `json:"warnings"`
}

// NewRequest is `lo new`.
type NewRequest struct {
	Name     string `json:"name"`
	Template string `json:"template"`
	// Services are the services of the template that the workspace has; empty means all. Each runs here, also when the
	// template gives it a default remote, unless Picks says where it runs. One that Picks, Share or Own names is
	// selected too.
	Services []string `json:"services,omitempty"`
	// Deps decides about the services that the selected ones need and that are not selected.
	Deps Deps `json:"deps,omitempty"`
	// Picks map a service or repo to a branch or a checkout path, and a service or resource to the remote it uses:
	// remote:<name> for one the template lists, or a URL.
	Picks map[string]string `json:"picks"`
	// Attrs map a service or resource that runs elsewhere to attributes of its remote for this workspace, which
	// replace the template's.
	Attrs map[string]map[string]string `json:"attrs,omitempty"`
	// Match is the --match text.
	Match string `json:"match"`
	// Context is the development context of the workspace. When empty, Match is the context.
	Context string `json:"context,omitempty"`
	// Isolation overrides the machine settings' isolation per resource.
	Isolation map[string]Isolation `json:"isolation"`
	Share     []string             `json:"share"`
	Own       []string             `json:"own"`
	// Env maps a service to variables that override the template's.
	Env map[string]map[string]string `json:"env"`
	// AllowDomains adds the template's domains that this machine has not approved to the settings; without it New
	// refuses with a [DomainsError].
	AllowDomains bool `json:"allowDomains"`
}

// UpRequest is `lo up`.
type UpRequest struct {
	Name string `json:"name"`
	// Services restricts the start to these services and what they reference; empty means all.
	// One the workspace does not have yet is added to it, to run here also when the template gives it a default remote.
	Services []string `json:"services"`
	// Deps decides about the services that an added one needs and the workspace does not have.
	Deps Deps `json:"deps,omitempty"`
	// Env maps a service to variables that override its env for this run.
	Env map[string]map[string]string `json:"env"`
	// Progress receives every event as it is recorded.
	Progress func(Event) `json:"-"`
	// Anyway starts even when the machine has less memory or disk free than the start takes on average.
	Anyway bool `json:"anyway"`
	// AllowDomains adds the template's domains that this machine has not approved to the settings; without it Up
	// refuses with a [DomainsError].
	AllowDomains bool `json:"allowDomains"`
	// Check only checks what the services need on this machine, and starts nothing: a refusal lists what is
	// missing.
	Check bool `json:"check"`
}

// UpResult is the workspace after `lo up` and the units that failed to start, with warnings such as a service that
// keeps running with other values than its template gives it now.
type UpResult struct {
	Workspace Workspace `json:"workspace"`
	Failed    []string  `json:"failed"`
	Warnings  []string  `json:"warnings,omitempty"`
	// Restarted are the changed services that `lo restart --changed` restarted. Other starts leave it out.
	Restarted []string `json:"restarted,omitzero"`
}

// Failure reports failed units, so `lo up` exits non-zero after printing the workspace.
func (r UpResult) Failure() error {
	if len(r.Failed) == 0 {
		return nil
	}

	return Errorf(Unavailable, "%d units failed: %s", len(r.Failed), strings.Join(r.Failed, ", "))
}
