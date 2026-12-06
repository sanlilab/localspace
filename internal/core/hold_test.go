package core_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
	"github.com/sanlilab/localspace/internal/core/state"
)

// probeEngine is a [crashEngine] that, each time it starts, stops or removes a unit, tries the lock of the unit's
// owner as another lo command would, and keeps what it did when the lock was free.
type probeEngine struct {
	crashEngine

	home    string
	changes map[string]int
	unheld  []string
}

// newProbeEngine returns a probeEngine whose home the caller sets once the core that uses it exists.
func newProbeEngine() *probeEngine {
	return &probeEngine{up: map[string]bool{}, starts: map[string]int{}, changes: map[string]int{}}
}

func (e *probeEngine) Start(ctx context.Context, u contract.Unit) (contract.Handle, error) {
	e.probe("start", u)

	return e.crashEngine.Start(ctx, u)
}

func (e *probeEngine) Stop(ctx context.Context, u contract.Unit, h contract.Handle) error {
	e.probe("stop", u)

	return e.crashEngine.Stop(ctx, u, h)
}

func (e *probeEngine) Remove(ctx context.Context, u contract.Unit, h contract.Handle) error {
	e.probe("removal", u)

	return e.crashEngine.Remove(ctx, u, h)
}

func (e *probeEngine) probe(what string, u contract.Unit) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.changes[u.Name]++

	unlock, free, err := state.TryLock(e.home, u.Owner)
	if err != nil {
		e.unheld = append(e.unheld, fmt.Sprintf("%s of %s: %v", what, u.Name, err))
	}

	if free {
		unlock()

		e.unheld = append(e.unheld, what+" of "+u.Name)
	}
}

// changed is how often the engine started, stopped or removed the units called names, or any unit when none.
func (e *probeEngine) changed(names ...string) int {
	e.mu.Lock()
	defer e.mu.Unlock()

	total := 0

	for name, n := range e.changes {
		if len(names) == 0 || slices.Contains(names, name) {
			total += n
		}
	}

	return total
}

// takeUnheld returns what the engine changed without the lock of the owner since it last did.
func (e *probeEngine) takeUnheld() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	out := e.unheld
	e.unheld = nil

	return out
}

// probedShop returns a core whose workspace shop-a is up on a [probeEngine], and the core's home. cms needs the
// shared db, orders needs nothing, and cms and db start again when they exit.
func probedShop(t *testing.T) (*core.Core, *probeEngine, string) {
	t.Helper()

	engine := newProbeEngine()
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c, home := newCoreAt(t, i, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  db:
    repo: app
    run: process
    command: "true"
    port: 5432
    ready: "true"
    shared: true
    restart: {policy: on-failure, delay: 1ms}
  cms:
    repo: app
    run: process
    command: "true"
    port: 8081
    ready: "true"
    depends_on: [db]
    restart: {policy: on-failure, delay: 1ms}
  orders: {repo: app, run: process, command: "true", port: 8080, ready: "true"}
`, newRepo(t, t.TempDir(), "app")))
	engine.home = home

	startShop(t, c, "shop-a")

	return c, engine, home
}

func heldByAnotherCommand(t *testing.T, home, owner string) func() {
	t.Helper()

	unlock, err := state.Lock(t.Context(), home, owner)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(unlock)

	return unlock
}

func shopID(t *testing.T, c *core.Core) string {
	t.Helper()

	ws, err := c.Get(t.Context(), "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	return ws.ID
}

func sharedDBID(t *testing.T, c *core.Core) string {
	t.Helper()

	instances, err := c.SharedList(t.Context())
	if err != nil || len(instances) != 1 {
		t.Fatalf("shared instances %+v, %v; want one", instances, err)
	}

	return instances[0].ID
}

// command is a lo command on the workspace shop-a, and what a failure calls it.
type command struct {
	name string
	run  func(ctx context.Context, c *core.Core) error
}

func upShop() command {
	return command{name: "up", run: func(ctx context.Context, c *core.Core) error {
		_, err := c.Up(ctx, contract.UpRequest{Name: "shop-a"})

		return err
	}}
}

func downShop() command {
	return command{name: "down", run: func(ctx context.Context, c *core.Core) error {
		_, err := c.Down(ctx, "shop-a", nil, false)

		return err
	}}
}

func restartShop(services ...string) command {
	name := strings.Join(append([]string{"restart"}, services...), " ")

	return command{name: name, run: func(ctx context.Context, c *core.Core) error {
		_, err := c.Restart(ctx, contract.UpRequest{Name: "shop-a", Services: services})

		return err
	}}
}

func removeShop() command {
	return command{name: "rm", run: func(ctx context.Context, c *core.Core) error {
		_, err := c.Remove(ctx, "shop-a", true)

		return err
	}}
}

func removeSharedDB() command {
	return command{name: "shared rm", run: func(ctx context.Context, c *core.Core) error {
		_, err := c.SharedRemove(ctx, "db@develop", true)

		return err
	}}
}

func restoreShop() command {
	return command{name: "restore", run: func(ctx context.Context, c *core.Core) error {
		_, err := c.Restore(ctx, contract.RestoreRequest{Workspace: "shop-a", Name: "first"})

		return err
	}}
}

// commandsThatKeepTheShop are the commands that change the workspace and leave it in place.
func commandsThatKeepTheShop() []command {
	return []command{
		upShop(), downShop(), restartShop(), restoreShop(),
		{name: "set", run: func(ctx context.Context, c *core.Core) error {
			_, err := c.Set(ctx, contract.SetRequest{Name: "shop-a"})

			return err
		}},
		{name: "db reset", run: func(ctx context.Context, c *core.Core) error {
			_, err := c.DBReset(ctx, "shop-a", "db")

			return err
		}},
		{name: "snapshot", run: func(ctx context.Context, c *core.Core) error {
			_, err := c.Snapshot(ctx, contract.SnapshotRequest{Workspace: "shop-a"})

			return err
		}},
		{name: "snapshot rm", run: func(ctx context.Context, c *core.Core) error {
			return c.SnapshotRemove(ctx, "shop-a", "first")
		}},
	}
}

// superviseCrashed crashes the service name and has the supervisor look until the service runs again.
func superviseCrashed(name string) func(t *testing.T, c *core.Core, engine *probeEngine) {
	return func(t *testing.T, c *core.Core, engine *probeEngine) {
		t.Helper()

		engine.crash(name)
		look(t, c.NewSupervisor(), func() bool { return serviceOf(t, c, name).Status == contract.UnitRunning })
	}
}

func commands(run ...command) func(t *testing.T, c *core.Core, engine *probeEngine) {
	return func(t *testing.T, c *core.Core, _ *probeEngine) {
		t.Helper()

		for _, cmd := range run {
			if err := cmd.run(t.Context(), c); err != nil {
				t.Fatalf("%s: %v", cmd.name, err)
			}
		}
	}
}

// Two lo commands never start, stop or remove the same units at once: whatever changes a unit does so under the lock
// of the workspace, or of the shared instance, that the unit belongs to. The engine tries that lock as another
// command would, each time it changes a unit.
//
//nolint:paralleltest,tparallel // the steps run in order on one workspace
func TestUnitsChangeOnlyUnderTheLockOfTheirOwner(t *testing.T) {
	t.Parallel()

	c, engine, _ := probedShop(t)

	// Each step finds every service running and leaves it so, but the last, which removes the workspace.
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, c *core.Core, engine *probeEngine)
	}{
		{"down and up", commands(downShop(), upShop())},
		{"restart", commands(restartShop())},
		{"restart of a shared service by name", commands(restartShop("db"))},
		{"the supervisor after a service exited", superviseCrashed("cms")},
		{"the supervisor after a shared service exited", superviseCrashed("db")},
		{"rm and shared rm", commands(removeShop(), removeSharedDB())},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := engine.changed()

			tc.run(t, c, engine)

			if engine.changed() == before {
				t.Error("no unit changed")
			}

			if got := engine.takeUnheld(); len(got) > 0 {
				t.Errorf("changed without the lock of the owner: %v", got)
			}
		})
	}
}

// stillWaits is how long a command gets to show that it does not wait for a lock. It bounds what these tests catch
// and fails no command that waits, however slow the machine is.
const stillWaits = 200 * time.Millisecond

// waitFor runs each of cmds while another lo command holds the lock of owner. Each must wait for that command: none
// may return, nor change the units called names (any unit when none), before the command is done, and each must go on
// then.
func waitFor(t *testing.T, c *core.Core, engine *probeEngine, home, owner string, cmds []command, names ...string) {
	t.Helper()

	type result struct {
		name string
		err  error
	}

	unlock := heldByAnotherCommand(t, home, owner)
	before := engine.changed(names...)
	done := make(chan result, len(cmds))

	for _, cmd := range cmds {
		go func() { done <- result{name: cmd.name, err: cmd.run(t.Context(), c)} }()
	}

	select {
	case r := <-done:
		t.Fatalf("%s returned %v while another command held the lock", r.name, r.err)
	case <-time.After(stillWaits):
	}

	if engine.changed(names...) != before {
		t.Error("units changed while another command held the lock")
	}

	unlock()

	for range cmds {
		select {
		case <-done:
		case <-time.After(time.Minute):
			t.Fatal("a command did not go on once the other command was done")
		}
	}
}

// A command that changes a workspace waits while another lo command holds the workspace, and goes on once that
// command is done. Those that leave the workspace in place wait at once, as commands do that are given while a long
// one runs.
func TestCommandsWaitForAWorkspaceThatAnotherCommandHolds(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		cmds []command
	}{
		{"the commands that leave the workspace in place", commandsThatKeepTheShop()},
		{"rm", []command{removeShop()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, engine, home := probedShop(t)

			waitFor(t, c, engine, home, shopID(t, c), tc.cmds)
		})
	}
}

// A command waits the same way for a shared instance that another lo command holds: the down that stops the
// instance, the up that starts it, and its removal.
//
//nolint:paralleltest,tparallel // the steps run in order on one workspace
func TestACommandWaitsForASharedInstanceThatAnotherCommandHolds(t *testing.T) {
	t.Parallel()

	c, engine, home := probedShop(t)
	instance := sharedDBID(t, c)

	// A step first brings the workspace to where its command changes the instance; the last removes the workspace.
	for _, tc := range []struct {
		name  string
		first command
		then  command
	}{
		{"the down that stops it", upShop(), downShop()},
		{"the up that starts it", downShop(), upShop()},
		{"its removal", removeShop(), removeSharedDB()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			commands(tc.first)(t, c, engine)

			waitFor(t, c, engine, home, instance, []command{tc.then}, "db")
		})
	}
}

// The supervisor does not wait for a workspace that another lo command holds, and leaves it to that command: it
// starts an exited service again only once the command is done.
func TestTheSupervisorLeavesAWorkspaceThatAnotherCommandHolds(t *testing.T) {
	t.Parallel()

	c, engine, home := probedShop(t)
	tick := c.NewSupervisor()

	engine.crash("cms")

	// The read records the exit, which a read of a held workspace does not.
	if got := serviceOf(t, c, "cms").Status; got != contract.UnitExited {
		t.Fatalf("cms reads %s after it exited, want exited", got)
	}

	unlock := heldByAnotherCommand(t, home, shopID(t, c))
	before := engine.changed()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	// Longer than the delay after which cms starts again.
	for range 10 {
		tick(ctx)
		time.Sleep(5 * time.Millisecond)
	}

	if ctx.Err() != nil {
		t.Fatal("the supervisor waited for the workspace")
	}

	if engine.changed() != before {
		t.Fatal("the supervisor changed units of a workspace that another command holds")
	}

	unlock()

	look(t, tick, func() bool { return serviceOf(t, c, "cms").Status == contract.UnitRunning })
}

// A command that starts services takes the workspace as the machine has it now, not as it was last read: it refuses
// a workspace whose worktree has just gone, with no read in between that marks the workspace broken.
func TestACommandRefusesAWorkspaceWhoseWorktreeHasJustGone(t *testing.T) {
	t.Parallel()

	for _, cmd := range []command{upShop(), restartShop(), restoreShop()} {
		t.Run(cmd.name, func(t *testing.T) {
			t.Parallel()

			c, worktree := shopOnAWorktree(t)

			if err := os.RemoveAll(worktree); err != nil {
				t.Fatal(err)
			}

			err := cmd.run(t.Context(), c)
			if e, ok := errors.AsType[*contract.Error](err); !ok || e.Code != contract.Conflict ||
				!strings.Contains(e.Message, worktree+" is gone") {
				t.Fatalf("it returned %v, want a conflict that says that %s is gone", err, worktree)
			}
		})
	}
}

// shopOnAWorktree returns a core whose workspace shop-a is up from a worktree that is not its own, and that
// worktree.
func shopOnAWorktree(t *testing.T) (*core.Core, string) {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	booking := newRepo(t, root, "booking-service")
	worktree := filepath.Join(root, "agent")
	git(t, booking, "worktree", "add", "--quiet", "-b", "feature/x", worktree)

	c := newCore(t, withProcessEngine(), "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true"}
`, booking))

	if _, err = c.New(t.Context(), contract.NewRequest{
		Name: "shop-a", Template: "shopping", Picks: map[string]string{"booking": "feature/x"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	return c, worktree
}
