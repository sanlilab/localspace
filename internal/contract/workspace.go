package contract

import (
	"fmt"
	"strings"
	"time"
)

// Workspace is one copy of a template with its sources, services and resources.
type Workspace struct {
	// ID is 8 random lowercase hex characters, fixed at creation; engine entries are named after it.
	ID       string `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Template string `json:"template"`
	Mode     string `json:"mode"`
	Status   string `json:"status"`
	// Context is the development context of the workspace, such as a ticket key: external sources pair it with the
	// workspaces of the same context. Empty when it has none.
	Context  string         `json:"context,omitempty"`
	Sources  []Source       `json:"sources"`
	Services []ServiceState `json:"services"`
	// Absent are the services of the template that the workspace does not have, because lo new selected others.
	Absent    []string        `json:"absent,omitempty"`
	Resources []ResourceState `json:"resources"`
	// External are what the services use from outside the workspace, such as a third party's sandbox API.
	External []RemoteUnit `json:"external,omitempty"`
}

// Workspace modes.
const (
	ModeTemplate = "template"
	ModeWorktree = "worktree"
)

// Workspace statuses.
const (
	StatusCreated  = "created"
	StatusStarting = "starting"
	StatusUp       = "up"
	StatusPartial  = "partial"
	StatusDown     = "down"
	StatusBroken   = "broken"
)

// Unit statuses kept in state, besides the engine's running, exited and missing.
const (
	UnitStopped  = "stopped"
	UnitStarting = "starting"
	// UnitStopping is a unit lo is stopping: it runs until its engine has stopped it.
	UnitStopping = "stopping"
	// UnitRestarting is a unit lo restarts, from before it stops until it is ready again or fails.
	UnitRestarting = "restarting"
	UnitFailed     = "failed"
	// UnitRemote is a service or resource that runs elsewhere and has no check that says whether it answers.
	UnitRemote = "remote"
	// UnitReachable and UnitUnreachable are a remote with a ready check, by what the check says.
	UnitReachable   = "reachable"
	UnitUnreachable = "unreachable"
	// UnitUnresolved is an external part none of whose sources is available; its Problem says why.
	UnitUnresolved = "unresolved"
	// UnitDone is a oneshot service that ran to completion and exited 0.
	UnitDone = "done"
)

// RemoteUnit is a service, a resource or a thing of the template that runs elsewhere. localspace never starts, stops or
// removes it; references read its URL and attributes. An external part may instead reach a service of another
// workspace on this machine, which its Workspace and Service name.
type RemoteUnit struct {
	// Name is the remote of the template that the workspace uses; empty for a URL entered for the workspace. For
	// a remote that has no local counterpart it is the remote's own name.
	Name string `json:"name,omitempty"`
	// URL is where it answers, with secrets masked; for a service of another workspace, its address on this host.
	URL string `json:"url"`
	// Status is UnitReachable or UnitUnreachable when the remote has a ready check, else UnitRemote. For a service
	// of another workspace it is the status of that service; UnitUnresolved when no source is available.
	Status string `json:"status"`
	// Problem says why an unreachable remote does not answer, or why no source of an external part is available.
	Problem string `json:"problem,omitempty"`
	// Attrs are the attributes the remote lists for this workspace, with secrets masked.
	Attrs map[string]string `json:"attrs,omitempty"`
	// Workspace and Service are the service of another workspace that an external part reaches.
	Workspace string `json:"workspace,omitempty"`
	Service   string `json:"service,omitempty"`
	// Source is the source of an external part that won: workspace:<name>, remote:<name> or a URL.
	Source string `json:"source,omitempty"`
	// Pick is what the workspace set an external part to, the same forms as Source; empty when the order of its
	// sources decides.
	Pick string `json:"pick,omitempty"`
}

// Label is how a remote unit reads next to the name of what it replaces: remote:staging, or its URL when entered.
func (r RemoteUnit) Label() string {
	if r.Name != "" {
		return "remote:" + r.Name
	}

	return r.URL
}

// Health values of a running service.
const (
	HealthHealthy   = "healthy"
	HealthUnhealthy = "unhealthy"
)

// ServiceState is one service of a workspace.
type ServiceState struct {
	Name string `json:"name"`
	Repo string `json:"repo"`
	// Image is the prebuilt image an image service runs, which has no repo.
	Image    string  `json:"image,omitempty"`
	Run      RunKind `json:"run"`
	Engine   string  `json:"engine"`
	Status   string  `json:"status"`
	HostPort int     `json:"hostPort,omitzero"`
	// Health is healthy or unhealthy while the service runs and its template says health; empty before its first
	// check, and for a service with no check. HealthReason is why the last check failed.
	Health       string `json:"health,omitempty"`
	HealthReason string `json:"healthReason,omitempty"`
	// Restarts is how many times lo started the service again by itself since the user last started it.
	Restarts int `json:"restarts,omitzero"`
	// Limits are the most memory and CPUs the template lets the service use; nil when it sets none.
	Limits *Limits `json:"limits,omitempty"`
	// PublicURL is the address the service was started with while it runs, and the one it gets on its next start
	// otherwise.
	PublicURL string `json:"publicUrl,omitempty"`
	// NextURL is the address a restart gives a running service when the settings changed since it started; empty
	// when they did not.
	NextURL string `json:"nextUrl,omitempty"`
	// Shared is "<service>@<ref>" when a shared instance serves it.
	Shared string `json:"shared,omitempty"`
	// Framework is what discovery recognized in its source (nestjs, vite, go, …); Command is what starts it as a
	// process, from the template or discovery; Setup is what runs before each start: the install, the template's or
	// the one discovery found, then the template's setup.
	Framework string `json:"framework,omitempty"`
	Command   string `json:"command,omitempty"`
	Setup     string `json:"setup,omitempty"`
	// StartedAt is when its current run started; its earlier runs' logs are kept.
	StartedAt time.Time `json:"startedAt,omitzero"`
	// Uses are the resources the service reaches, through its env's references or a mount, by resource.
	Uses []ResourceUse `json:"uses,omitempty"`
	// Refers are the other services it refers to, through its env's references or the template's depends_on, by
	// service.
	Refers []ServiceUse `json:"refers,omitempty"`
	// Remote is set when the service runs elsewhere in this workspace; it then has no unit, port or source.
	Remote *RemoteUnit `json:"remote,omitempty"`
	// Changes are the fields a restart would give the running service another value: what the template, the
	// secrets, the workspace's env and what its external parts resolve to give it now against what it started with.
	Changes []Change `json:"changes,omitempty"`
	// Users are the services of other workspaces that reached it through an external part when they last started.
	Users []ExternalUser `json:"users,omitempty"`
	// Aliases are the fixed host names of the template that this workspace answers now, through a checkout.
	Aliases []string `json:"aliases,omitempty"`
}

// Change is one field of a running service that has another value now than when it started.
type Change struct {
	// Field is run, command, install, setup, image, port, ports, memory, cpus, a container option, env.<NAME>,
	// mount.<target> or external.<part>. A command that discovery found in the source is not a field.
	Field string `json:"field"`
	// Was is the value the service started with, and Now the value a restart gives it; empty when it had none.
	// A secret's value is [Masked] on each side that has one.
	Was string `json:"was"`
	Now string `json:"now"`
}

// ChangedFields lists the fields of changes, as a table cell or a warning names what a restart changes.
func ChangedFields(changes []Change) string {
	fields := make([]string, 0, len(changes))

	for _, c := range changes {
		fields = append(fields, c.Field)
	}

	return strings.Join(fields, ", ")
}

// ExternalUser is a service of a different workspace that reaches a service through its external part Part.
type ExternalUser struct {
	Workspace string `json:"workspace"`
	Service   string `json:"service"`
	Part      string `json:"part"`
	// Running says the user runs now, which keeps lo down of the service from stopping it without force.
	Running bool `json:"running"`
}

// ServiceUse is how one service refers to another service of its workspace, which a shared instance may run.
type ServiceUse struct {
	Service string `json:"service"`
	// Vars are the env variables whose values refer to the service, with the attribute each reads.
	Vars []UsedVar `json:"vars,omitempty"`
	// DependsOn is set when the template lists the service in depends_on.
	DependsOn bool `json:"dependsOn,omitempty"`
}

// ResourceUse is how one service reaches one resource.
type ResourceUse struct {
	Resource string `json:"resource"`
	// Vars are the env variables whose values refer to the resource, with the attribute each reads.
	Vars []UsedVar `json:"vars,omitempty"`
	// Mount is where the service mounts the resource, a volume; empty when it does not.
	Mount string `json:"mount,omitempty"`
}

// UsedVar is an env variable that reads an attribute of a resource or service, such as DB_URL reading url.
type UsedVar struct {
	Name string `json:"name"`
	Attr string `json:"attr"`
}

// ResourceState is one resource of a workspace.
type ResourceState struct {
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Isolation Isolation `json:"isolation"`
	// Version is the server's major version, such as 16; 0 when the template names none.
	Version int `json:"version,omitzero"`
	// Image is the image the template runs in place of the kind's official one.
	Image string `json:"image,omitempty"`
	// Server is the user's server a database-isolation resource lives on; empty for a server localspace runs.
	Server    string    `json:"server,omitempty"`
	Status    string    `json:"status"`
	HostPort  int       `json:"hostPort,omitzero"`
	Shared    string    `json:"shared,omitempty"`
	StartedAt time.Time `json:"startedAt,omitzero"`
	// MountedBy are the services a volume is mounted into, and where; volumes run nothing themselves.
	MountedBy []VolumeMount `json:"mountedBy,omitempty"`
	// Remote is set when the resource runs elsewhere in this workspace; localspace provides nothing for it.
	Remote *RemoteUnit `json:"remote,omitempty"`
}

// VolumeMount is where a service mounts a volume resource.
type VolumeMount struct {
	Service string `json:"service"`
	Path    string `json:"path"`
}

// DataSize is the bytes a resource's volumes hold.
type DataSize struct {
	Resource string `json:"resource"`
	Bytes    int64  `json:"bytes"`
}

// Removal is what `lo rm` removed.
type Removal struct {
	Workspace        string   `json:"workspace"`
	RemovedWorktrees []string `json:"removedWorktrees"`
	// KeptWorktrees are the worktrees that stay because others run from them, on the same branch.
	KeptWorktrees    []KeptWorktree `json:"keptWorktrees,omitempty"`
	DroppedResources []string       `json:"droppedResources"`
	// Leftovers are what lo could not clean up once the workspace was forgotten, each with what holds it, such as a
	// keeper that could not forget it. The workspace is gone all the same.
	Leftovers []string `json:"leftovers,omitempty"`
}

// KeptWorktree is a worktree that its workspace left to the ones that use it. The last of them removes it.
type KeptWorktree struct {
	Path string `json:"path"`
	// Repo is the repository in the template, and Ref the branch that the worktree has.
	Repo string `json:"repo"`
	Ref  string `json:"ref"`
	// UsedBy are the workspaces, and the shared instances as <service>@<ref>, that run from it.
	UsedBy []string `json:"usedBy"`
}

// String says that the worktree stays, and for whom.
func (k KeptWorktree) String() string {
	return fmt.Sprintf("kept worktree %s: used by %s", k.Path, strings.Join(k.UsedBy, ", "))
}

// Failure reports the leftovers, so `lo rm` exits non-zero after printing what it removed. It is no conflict: the
// workspace is gone, and removing it again with force would find nothing.
func (r Removal) Failure() error {
	if len(r.Leftovers) == 0 {
		return nil
	}

	return Errorf(Unavailable, "removed %s, but: %s", r.Workspace, strings.Join(r.Leftovers, "; "))
}

// SharedInstance is one instance of a service that several workspaces use.
type SharedInstance struct {
	ID       string `json:"id"`
	Template string `json:"template"`
	Service  string `json:"service"`
	Ref      string `json:"ref"`
	Status   string `json:"status"`
	// Run and Framework are how its service runs and what discovery recognized in it, for its logo.
	Run       RunKind `json:"run,omitempty"`
	Framework string  `json:"framework,omitempty"`
	// Users are the workspaces that use it.
	Users     []string `json:"users"`
	HostPort  int      `json:"hostPort,omitzero"`
	PublicURL string   `json:"publicUrl,omitempty"`
	// NextURL is what a restart gives the instance's service when the settings changed since it started.
	NextURL string `json:"nextUrl,omitempty"`
}

// EnvVar is one variable of a service's resolved env.
type EnvVar struct {
	Name string `json:"name"`
	// Value is "********" when Secret is set and the value was not revealed.
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
}

// Masked replaces a secret's value in output.
const Masked = "********"

// LogLine is one line of a unit's log.
type LogLine struct {
	Unit string `json:"unit"`
	Line string `json:"line"`
}

// Event is one state change, kept in the events table.
type Event struct {
	Seq int64     `json:"seq"`
	At  time.Time `json:"at"`
	// Owner is a workspace ID or a shared instance ID.
	Owner   string `json:"owner"`
	Type    string `json:"type"`
	Unit    string `json:"unit,omitempty"`
	Message string `json:"message"`
}

// Event types.
const (
	EventWorkspaceCreated    = "workspace.created"
	EventRemoteChanged       = "remote.changed"
	EventServicesAdded       = "services.added"
	EventSourceMaterialized  = "source.materialized"
	EventUnitBuilding        = "unit.building"
	EventUnitStarting        = "unit.starting"
	EventUnitReady           = "unit.ready"
	EventUnitFailed          = "unit.failed"
	EventUnitStopping        = "unit.stopping"
	EventUnitStopped         = "unit.stopped"
	EventUnitRestarting      = "unit.restarting"
	EventUnitRemoved         = "unit.removed"
	EventResourceProvisioned = "resource.provisioned"
	EventResourceSeeded      = "resource.seeded"
	EventResourceDropped     = "resource.dropped"
	EventResourceSnapshot    = "resource.snapshot"
	EventResourceRestored    = "resource.restored"
	EventWorktreeRemoved     = "worktree.removed"
	EventWorkspaceBroken     = "workspace.broken"
	EventWorkspaceRemoved    = "workspace.removed"
	// EventWorkspaceStatus carries a workspace's or shared instance's new status as its message.
	EventWorkspaceStatus = "workspace.status"
	// EventUnitExited is a unit its engine found stopped without lo stopping it.
	EventUnitExited = "unit.exited"
	// EventUnitRestarted is a unit lo started again by itself, because it exited or was unhealthy.
	EventUnitRestarted = "unit.restarted"
	// EventUnitHealth is a change of a unit's health.
	EventUnitHealth = "unit.health"
)
