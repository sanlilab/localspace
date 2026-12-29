package ui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gofrs/flock"
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// stopWait is how long lo ui stop waits for the server to end: the server gives its requests [shutdownWait].
const stopWait = shutdownWait + startWait

// stoppedServer is what `lo ui stop` reports.
type stoppedServer struct {
	Stopped bool `json:"stopped"`
}

func stopCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop lo ui serve, which lo ui started in the background",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (stoppedServer, error) {
				ran, err := dashboard{i: i}.Stop(cmd.Context())

				return stoppedServer{Stopped: ran}, err
			},
			func(w io.Writer, s stoppedServer) error {
				msg := "the dashboard is not running"
				if s.Stopped {
					msg = "stopped the dashboard; lo ui starts it again"
				}

				_, err := fmt.Fprintln(w, msg)

				return err
			},
		),
	}
}

// dashboard implements [contract.Dashboard].
type dashboard struct {
	i do.Injector
}

// Stop implements [contract.Dashboard]: it asks the server to end through its admin route, which only lo on this
// machine reaches, and waits until the server lets go of its lock.
func (d dashboard) Stop(ctx context.Context) (bool, error) {
	files, port, err := d.running(ctx)
	if err != nil || port == 0 {
		return false, err
	}

	var answer health

	base := fmt.Sprintf("http://127.0.0.1:%d/", port)
	if err = adminRequest(ctx, base, files, http.MethodPost, "stop", &answer); err != nil {
		return true, err
	}

	return true, waitUnlocked(ctx, files.lock)
}

// running are the files of this home's server and its port, 0 when none runs.
func (d dashboard) running(ctx context.Context) (paths, int, error) {
	home, err := config.EnsureHomeOf(d.i)
	if err != nil {
		return paths{}, 0, err
	}

	files := filesOf(home)
	port, err := serverPort(ctx, files, 0)

	return files, port, err
}

// waitUnlocked polls the lock file until no server holds it.
func waitUnlocked(ctx context.Context, file string) error {
	lock := flock.New(file)
	deadline := time.Now().Add(stopWait)

	for {
		locked, err := lock.TryLock()
		if err != nil {
			return fmt.Errorf("check %s: %w", file, err)
		}

		if locked {
			return lock.Unlock()
		}

		if time.Now().After(deadline) {
			return contract.Errorf(contract.Unavailable,
				"lo ui serve did not stop within %s; see ~/.localspace/logs/ui.log", stopWait)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for the dashboard to stop: %w", ctx.Err())
		case <-time.After(pollStart):
		}
	}
}
