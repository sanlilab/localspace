package hostproc

import (
	"errors"
	"syscall"
	"time"
)

const (
	busyTries = 10
	busyWait  = 50 * time.Millisecond
)

// RetryBusy runs start, which executes a binary, again while it fails with ETXTBSY, for half a second at most. On
// Linux, executing a binary this process has just written fails so while a child forked at the same moment still
// holds the written file open, until that child execs (golang/go#22315).
func RetryBusy(start func() error) error {
	for try := 1; ; try++ {
		err := start()
		if !errors.Is(err, syscall.ETXTBSY) || try == busyTries {
			return err
		}

		time.Sleep(busyWait)
	}
}
