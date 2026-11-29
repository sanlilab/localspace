//go:build unix

package sdk

import (
	"os/exec"
	"syscall"
	"time"
)

// endWaitDelay is how long a cancelled command's Wait waits for its output to close after its group was killed: a
// process that left the group may hold the pipes open.
const endWaitDelay = 5 * time.Second

// EndGroupOnCancel makes cmd, made by [exec.CommandContext], run in a process group of its own and kill the whole
// group when its context ends, which an [Engine]'s Exec must do: killing the command alone leaves what it started,
// such as a test runner's workers, running. Call it before cmd starts. The group no longer is the terminal's
// foreground group, so do not use it for a command an interactive terminal drives.
func EndGroupOnCancel(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}

	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = endWaitDelay
}
