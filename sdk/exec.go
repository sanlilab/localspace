package sdk

import (
	"os/exec"
	"time"
)

// endWaitDelay is how long a cancelled command's Wait waits for its output to close after its processes were
// killed: a process that escaped them may hold the pipes open.
const endWaitDelay = 5 * time.Second

// EndGroupOnCancel makes cmd, made by [exec.CommandContext], end with everything it started when its context ends,
// which an [Engine]'s Exec must do: killing the command alone leaves what it started, such as a test runner's
// workers, running. Call it before cmd starts. On Unix cmd runs in a process group of its own, which is killed; that
// group no longer is the terminal's foreground group, so do not use it for a command an interactive terminal
// drives. On Windows taskkill ends cmd's process tree.
func EndGroupOnCancel(cmd *exec.Cmd) {
	endGroupOnCancel(cmd)
	cmd.WaitDelay = endWaitDelay
}
