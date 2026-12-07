package state

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

// lockOf is the lock file of owner in home/locks, whose directory it creates.
func lockOf(home, owner string) (*flock.Flock, error) {
	dir := filepath.Join(home, "locks")
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("create %s: %w", dir, err)
	}

	return flock.New(filepath.Join(dir, owner+".lock")), nil
}

// TryLock is [Lock] without waiting: the bool is false when another operation holds the owner's lock. Reading code
// uses it to leave an owner alone while an operation on it is changing its units.
func TryLock(home, owner string) (func(), bool, error) {
	lock, err := lockOf(home, owner)
	if err != nil {
		return nil, false, err
	}

	locked, err := lock.TryLock()
	if err != nil {
		return nil, false, fmt.Errorf("lock %s: %w", owner, err)
	}

	if !locked {
		return nil, false, nil
	}

	return func() { _ = lock.Unlock() }, true, nil
}

// RemoveLock deletes the lock file of owner, which is gone: nothing is left of it in home. A command that waits on the
// file, or opens it again, takes a lock of nothing and finds the owner gone.
func RemoveLock(home, owner string) error {
	err := os.Remove(filepath.Join(home, "locks", owner+".lock"))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove the lock of %s: %w", owner, err)
	}

	return nil
}
