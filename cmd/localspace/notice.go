package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/release"
)

// noUpdateCheck is the environment variable that turns the update notice off.
const noUpdateCheck = "LOCALSPACE_NO_UPDATE_CHECK"

// noticeAfter prints to w, once a day at most, that a newer release is out. It looks at the end of a command, for
// at most two seconds, and only when w is a terminal, the output is not JSON and the user did not turn it off.
func noticeAfter(w io.Writer) func(context.Context, kernel.Done) {
	return func(ctx context.Context, done kernel.Done) {
		if done.JSON || os.Getenv(noUpdateCheck) != "" || quiet(topLevel(done.Command)) {
			return
		}

		if f, ok := w.(*os.File); !ok || !term.IsTerminal(int(f.Fd())) {
			return
		}

		file, err := config.Path()
		if err != nil {
			return
		}

		if settings, loadErr := config.LoadFile(file); loadErr != nil || !settings.Updates.Checks() {
			return
		}

		home, err := config.Home()
		if err != nil {
			return
		}

		if msg := release.Notice(ctx, release.API, home, done.Version.Version, time.Now()); msg != "" {
			_, _ = fmt.Fprintln(w, msg)
		}
	}
}

// topLevel is the name of the command of the command line that hangs from the root.
func topLevel(cmd *cobra.Command) string {
	for cmd.HasParent() && cmd.Parent().HasParent() {
		cmd = cmd.Parent()
	}

	return cmd.Name()
}

// quiet reports whether the top-level command never prints the notice: the update itself, commands that tell the
// version, commands that run long or serve a program's input, and what a shell runs for completion.
func quiet(command string) bool {
	switch command {
	case "self-update", "about", "version", "ui", "mcp", "supervise", "completion", "help",
		cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
		return true
	default:
		return false
	}
}
