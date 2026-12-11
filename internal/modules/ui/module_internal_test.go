package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofrs/flock"
)

// A server holds its lock a moment before it writes ui.json, and still holds it a moment after it removed the file
// while it stops. lo ui in that moment must not take it for no server at all: the server it started then exits on
// the lock, and lo ui waited for an answer that never came. It waits for the server to settle instead.
func TestServerPortWaitsForAServerThatHoldsTheLockWithoutItsAddress(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		settle func(files paths, lock *flock.Flock) error
		want   int
	}{
		{"starting", func(files paths, _ *flock.Flock) error {
			return os.WriteFile(files.info, []byte(`{"port": 7333, "pid": 1}`), fileMode)
		}, 7333},
		{"stopping", func(_ paths, lock *flock.Flock) error { return lock.Unlock() }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			files := filesOf(t.TempDir())
			if err := os.MkdirAll(filepath.Dir(files.lock), dirMode); err != nil {
				t.Fatal(err)
			}

			lock := flock.New(files.lock)
			if _, err := lock.TryLock(); err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _ = lock.Unlock() })

			settled := make(chan error, 1)

			time.AfterFunc(300*time.Millisecond, func() { settled <- tc.settle(files, lock) })

			port, err := serverPort(t.Context(), files, 0)
			if err != nil || port != tc.want {
				t.Fatalf("serverPort = %d, %v; want %d once the server settled", port, err, tc.want)
			}

			if err = <-settled; err != nil {
				t.Fatal(err)
			}
		})
	}
}
