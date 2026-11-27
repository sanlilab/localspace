package state

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

// TryLock is [Lock] without waiting: the bool is false when another operation holds the owner's lock. Reading code
// uses it to leave an owner alone while an operation on it is changing its units.
func TryLock(home, owner string) (func(), bool, error) {
	dir := filepath.Join(home, "locks")
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, false, fmt.Errorf("create %s: %w", dir, err)
	}

	lock := flock.New(filepath.Join(dir, owner+".lock"))

	locked, err := lock.TryLock()
	if err != nil {
		return nil, false, fmt.Errorf("lock %s: %w", owner, err)
	}

	if !locked {
		return nil, false, nil
	}

	return func() { _ = lock.Unlock() }, true, nil
}
