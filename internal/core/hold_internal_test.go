package core

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// lockCore is a core on a store of its own, with no engine: enough to take and refuse locks.
func lockCore(t *testing.T) *Core {
	t.Helper()

	home := t.TempDir()

	store, err := state.Open(t.Context(), filepath.Join(home, "localspace.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Shutdown(context.Background()) })

	return New(config.Fixed(config.Settings{}), home, store, do.New())
}

func insertWorkspace(t *testing.T, c *Core, id, name string) db.Workspace {
	t.Helper()

	if err := c.store.Q().InsertWorkspace(t.Context(), db.InsertWorkspaceParams{
		ID: id, Name: name, Slug: name, Template: "shop", Mode: "template", Status: contract.StatusDown,
	}); err != nil {
		t.Fatal(err)
	}

	row, err := c.workspaceRow(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}

	return row
}

// assertGone checks that err says the owner is not there any more, and that the lock was given back: a command that
// waited behind a removal must not keep the next one waiting.
func assertGone(t *testing.T, c *Core, id string, err error, what string) {
	t.Helper()

	var e *contract.Error
	if !errors.As(err, &e) || e.Code != contract.NotFound || e.Message != what {
		t.Errorf("got %v; want not found: %s", err, what)
	}

	release, free, lockErr := state.TryLock(c.home, id)
	if lockErr != nil || !free {
		t.Fatalf("the lock of %s is still taken (%v)", id, lockErr)
	}

	release()
}

// A command reads a workspace, then waits for its lock while lo rm removes it. Once it has the lock it says that the
// workspace is gone, as it would have before the wait, and does not go on with a row that is no longer there: lo up
// failed with "sql: no rows in result set".
func TestALockOnAWorkspaceRemovedDuringTheWaitSaysItIsGone(t *testing.T) {
	t.Parallel()

	c := lockCore(t)
	row := insertWorkspace(t, c, "1f2e3d4c", "shop-a")

	// lo rm finished while the command waited.
	if err := c.store.Q().DeleteWorkspace(t.Context(), row.ID); err != nil {
		t.Fatal(err)
	}

	_, err := c.lock(t.Context(), row)
	assertGone(t, c, row.ID, err, "no workspace shop-a")

	_, ok, err := c.tryLock(t.Context(), row)
	if ok {
		t.Error("tryLock took a workspace that is gone")
	}

	assertGone(t, c, row.ID, err, "no workspace shop-a")
}

// The same holds for a shared instance, which lo shared rm removes.
func TestALockOnASharedInstanceRemovedDuringTheWaitSaysItIsGone(t *testing.T) {
	t.Parallel()

	c := lockCore(t)
	consumer := insertWorkspace(t, c, "1f2e3d4c", "shop-a")
	inst := db.SharedInstance{ID: sharedPrefix + "5a6b7c8d", Template: "shop", Service: "db", Ref: "main"}

	if err := c.store.Q().InsertSharedInstance(t.Context(), db.InsertSharedInstanceParams(inst)); err != nil {
		t.Fatal(err)
	}

	if err := c.store.Q().DeleteSharedInstance(t.Context(), inst.ID); err != nil {
		t.Fatal(err)
	}

	_, err := c.lock(t.Context(), sharedRow(inst, consumer))
	assertGone(t, c, inst.ID, err, "no shared instance db@main")
}

// A workspace that is still there is locked as before.
func TestALockOnAWorkspaceThatIsThereIsTaken(t *testing.T) {
	t.Parallel()

	c := lockCore(t)
	row := insertWorkspace(t, c, "1f2e3d4c", "shop-a")

	h, err := c.lock(context.Background(), row)
	if err != nil {
		t.Fatal(err)
	}

	if _, free, _ := state.TryLock(c.home, row.ID); free {
		t.Error("the lock is free while the hold has it")
	}

	h.release()
}
