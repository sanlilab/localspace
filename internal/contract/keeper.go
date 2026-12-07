package contract

import "context"

// KeeperPrefix starts the injector name of every [Keeper] that a module provides: keeper.<name>.
const KeeperPrefix = "keeper."

// Owner is a workspace, or a shared instance, as a [Keeper] hears of it.
type Owner struct {
	// ID is fixed when the owner is made and never given to another: a keeper keys what it keeps by it.
	ID string `json:"id"`
	// Name is what the commands of [Core] call the owner: a workspace's name, or <service>@<ref> for a shared
	// instance.
	Name string `json:"name"`
	// Slug names the owner's directories in the localspace home, such as logs/<slug>. No two workspaces have one slug
	// at a time, but a later workspace can get the slug of one that is gone: the slug comes from the name.
	Slug string `json:"slug"`
	// Shared says that the owner is a shared instance, not a workspace.
	Shared bool `json:"shared"`
}

// Keeper is a part of lo that keeps something for each workspace and shared instance, such as its logs, its
// snapshots or a forwarder to its ports, and so must hear when one goes. A module provides one as keeper.<name>,
// with Keeper as the type of the service: lo finds no keeper that is provided as its own type, and then refuses
// every removal until --force, as for a keeper whose provider fails. lo's own keepers are part of the core.
//
// Each step in the life of an owner tells the modules' keepers first, by name, then lo's own: a module's keeper so
// still finds what lo keeps for the owner. lo holds the lock of the owner meanwhile. A keeper may read through
// [Core]; a command of [Core] that changes a workspace or a shared instance would wait for that lock. A step can run
// again for the same owner, after a removal that was refused or cut short, so a keeper does what is left to do and
// takes what is already done as done.
type Keeper interface {
	// Forget deletes what the keeper keeps for o, which lo removes: the units, resources and worktrees of o are
	// gone, and its records go next, whatever Forget returns. An error stops nothing: it is one of the leftovers of
	// the [Removal], and every other keeper forgets o all the same.
	Forget(ctx context.Context, o Owner) error
}

// Releaser is a [Keeper] that lets go of an owner, or takes a last look at it, before lo removes anything of it. It
// is optional.
type Releaser interface {
	// Release runs once lo's own checks let the removal of o go ahead, while all of o is still there. An error
	// refuses the removal, with --force too: the releasers after it do not run, and nothing of o is removed. lo
	// does not undo what Release did before the refusal, of this keeper or of those before it, so a Release
	// lets go only of what o works without.
	Release(ctx context.Context, o Owner) error
}

// StopObserver is a [Keeper] that takes something from the units of an owner before they stop, such as a last
// measure. It is optional.
type StopObserver interface {
	// Stopping runs before lo down, restart, restore and rm stop units of o, before lo set stops a unit that
	// restarts on a new ref or moves to a remote, and before such a command stops a shared instance that it leaves
	// unused. It gets the names of the units that the command stops: every one that was ever started, also one that
	// exited or that an earlier command stopped. It cannot keep them from stopping. No other stop runs it: not the
	// supervisor's of a unit over its memory limit.
	Stopping(ctx context.Context, o Owner, units []string)
}
