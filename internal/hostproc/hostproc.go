// Package hostproc is what runs commands on the host have in common: the native and pm2 engines, and the setup and
// ready commands of the core. It covers a command's environment, its exit code and its log file.
package hostproc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"

	"github.com/nxadm/tail"
)

// Environ is this process's environment with env added in key order, so that env wins over a variable of the same
// name.
func Environ(env map[string]string) []string {
	out := os.Environ()
	for _, k := range slices.Sorted(maps.Keys(env)) {
		out = append(out, k+"="+env[k])
	}

	return out
}

// Command is argv, which must not be empty, run in dir with env added to this process's environment.
func Command(ctx context.Context, dir string, env map[string]string, argv []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // G204: the user's own command.
	cmd.Dir, cmd.Env = dir, Environ(env)

	return cmd
}

// ExitCode is the outcome of cmd's Run, which returned err: a command that ran and exited non-zero reports its exit
// code, not an error.
func ExitCode(cmd *exec.Cmd, err error) (int, error) {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), nil
	}

	if err != nil {
		return 0, fmt.Errorf("run %s: %w", cmd.Args[0], err)
	}

	return 0, nil
}

// TailLog opens the log file; with follow it goes on reading what is appended, and waits for a file that does not
// exist yet. The caller reports an error, such as a log that does not exist, in its own terms.
func TailLog(file string, follow bool) (*tail.Tail, error) {
	return tail.TailFile(file, tail.Config{
		Follow: follow, ReOpen: follow, MustExist: !follow, Logger: tail.DiscardingLogger,
	})
}

// CopyLines writes the lines of t to w until ctx ends or, without follow, the file ends, and cleans t up.
func CopyLines(ctx context.Context, t *tail.Tail, w io.Writer) error {
	defer t.Cleanup()

	for {
		select {
		case <-ctx.Done():
			_ = t.Stop()

			return nil
		case line, ok := <-t.Lines:
			if !ok {
				return nil
			}

			if line.Err != nil {
				return fmt.Errorf("read %s: %w", t.Filename, line.Err)
			}

			if _, err := fmt.Fprintln(w, line.Text); err != nil {
				return err
			}
		}
	}
}
