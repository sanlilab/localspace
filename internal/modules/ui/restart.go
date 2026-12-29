package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

// replaceFlag makes lo ui serve take the place of the server that runs.
const replaceFlag = "replace"

// replaceWait is how long Restart waits for the new server: it starts, and the one before it ends.
const replaceWait = startWait + stopWait

// Restart implements [contract.Dashboard]. The new server ends the one that runs, and this command only waits: a
// terminal of the dashboard, where this command may run, ends with the old server.
func (d dashboard) Restart(ctx context.Context, exe string) (bool, error) {
	files, port, err := d.running(ctx)
	if err != nil || port == 0 {
		return false, err
	}

	before, _, err := readServer(files)
	if err != nil {
		return true, err
	}

	if err = startServer(exe, files, port, "--"+replaceFlag); err != nil {
		return true, err
	}

	if err = waitReplaced(ctx, files, before.PID); err != nil {
		return true, err
	}

	return true, waitHealthy(ctx, fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
}

// waitReplaced polls until a server other than the process before has written its address.
func waitReplaced(ctx context.Context, files paths, before int) error {
	deadline := time.Now().Add(replaceWait)

	for {
		now, _, err := readServer(files)
		if err != nil {
			return err
		}

		if now.PID != 0 && now.PID != before {
			return nil
		}

		if time.Now().After(deadline) {
			return contract.Errorf(contract.Unavailable,
				"the new lo ui serve did not start within %s; see ~/.localspace/logs/ui.log", replaceWait)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for the new dashboard: %w", ctx.Err())
		case <-time.After(pollStart):
		}
	}
}
