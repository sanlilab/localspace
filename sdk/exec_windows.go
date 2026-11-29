package sdk

import (
	"context"
	"os/exec"
	"strconv"
)

func endGroupOnCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		// cmd's context has ended already.
		pid := strconv.Itoa(cmd.Process.Pid)

		return exec.CommandContext(context.Background(), "taskkill", "/T", "/F", "/PID", pid).Run()
	}
}
