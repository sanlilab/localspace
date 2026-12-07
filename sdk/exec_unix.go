//go:build unix

package sdk

import (
	"errors"
	"os/exec"
	"syscall"
	"time"
)

// killAgainEvery is how often a cancelled command's group is killed again until none of it is left.
const killAgainEvery = 10 * time.Millisecond

func endGroupOnCancel(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}

	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error {
		pgid := cmd.Process.Pid
		err := syscall.Kill(-pgid, syscall.SIGKILL)

		go killUntilGone(pgid)

		return err
	}
}

// killUntilGone kills group pgid again until it is gone, for at most endWaitDelay. A process that forks while its
// group is killed can miss the signal for the new child (macOS), which would run on and hold the command's output
// open. The group is gone once Wait has reaped the command and init its orphans.
func killUntilGone(pgid int) {
	for deadline := time.Now().Add(endWaitDelay); time.Now().Before(deadline); {
		time.Sleep(killAgainEvery)

		if errors.Is(syscall.Kill(-pgid, syscall.SIGKILL), syscall.ESRCH) {
			return
		}
	}
}
