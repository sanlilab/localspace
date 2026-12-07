//go:build unix

package native_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/engine/native"
)

func start(t *testing.T, command string) (contract.Unit, contract.Handle, int) {
	t.Helper()

	dir := t.TempDir()
	u := contract.Unit{Owner: "ws", Name: "web", Dir: dir, Command: command, LogFile: filepath.Join(dir, "web.log")}

	h, err := native.Engine{}.Start(t.Context(), u)
	if err != nil {
		t.Fatal(err)
	}

	pid, err := strconv.Atoi(h["pid"])
	if err != nil {
		t.Fatalf("handle %v: %v", h, err)
	}

	return u, h, pid
}

func groupAlive(pid int) bool {
	return !errors.Is(syscall.Kill(-pid, 0), syscall.ESRCH)
}

// A dev server's watcher children must stop with it: `lo down` that leaves `sleep`, `node` or `esbuild` children
// behind keeps ports and files busy.
func TestStopEndsTheWholeProcessGroup(t *testing.T) {
	t.Parallel()

	u, h, pid := start(t, "sleep 60 & sleep 60")

	if err := (native.Engine{}).Stop(t.Context(), u, h); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for groupAlive(pid) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}

	if groupAlive(pid) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)

		t.Fatal("processes of the group survived Stop")
	}
}

// startMoved starts a unit whose command runs argv in a process group of its own, as pnpm runs a package script, and
// returns argv's PID once it moved. The cleanup kills it whatever the test did.
func startMoved(t *testing.T, argv string) (contract.Unit, contract.Handle, int) {
	t.Helper()

	pidFile := filepath.Join(t.TempDir(), "pid")
	u, h, pid := start(t, `perl -e 'setpgrp(0, 0); exec @ARGV' `+argv+" > /dev/null & echo $! > "+pidFile+"; wait")
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })

	var child int
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		b, _ := os.ReadFile(pidFile)
		if child, _ = strconv.Atoi(strings.TrimSpace(string(b))); child == 0 {
			continue
		}

		if pgid, err := syscall.Getpgid(child); err == nil && pgid == child {
			t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })

			return u, h, child
		}
	}

	t.Fatal("the command's child did not move to a group of its own")

	return u, h, 0
}

// pnpm runs `next dev` in a process group of its own. Stopping the unit's group alone ended pnpm and left next
// running, orphaned, holding its port.
func TestStopEndsWhatMovedToAnotherGroup(t *testing.T) {
	t.Parallel()

	u, h, child := startMoved(t, "sleep 60")

	if err := (native.Engine{}).Stop(t.Context(), u, h); err != nil {
		t.Fatal(err)
	}

	// The killed child is reparented to init, which reaps it a moment later (Linux).
	deadline := time.Now().Add(5 * time.Second)
	for groupAlive(child) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}

	if groupAlive(child) {
		t.Fatal("a process in a group of its own survived Stop")
	}
}

// An agent gives up on a command through lo mcp by cancelling the call: the command must end with everything it
// started. Killing the command alone left a test runner's children running, and holding its output open.
func TestCancelledExecEndsWhatTheCommandStarted(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() {
		_, err := native.Engine{}.Exec(ctx, contract.Unit{Dir: dir}, nil,
			[]string{"sh", "-c", "echo $$ > " + pidFile + "; sleep 60 & sleep 60"},
			contract.Stdio{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard})
		done <- err
	}()

	var pid int
	for deadline := time.Now().Add(5 * time.Second); pid == 0 && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
		b, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}

	if pid == 0 {
		t.Fatal("the command did not start")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("a cancelled exec did not return")
	}

	// The killed background sleep is reparented to init, which reaps it a moment later (Linux).
	deadline := time.Now().Add(5 * time.Second)
	for groupAlive(pid) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}

	if groupAlive(pid) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)

		t.Fatal("processes the command started survived its cancel")
	}
}

// A group killed while one of its processes forks can miss the new child, which then runs on and holds the command's
// output open (macOS): the exec returned only after its 5 s wait for the output, and left the child running. The
// first cancelled exec above failed that way under load; a command that forks without a pause makes it likely.
func TestCancelledExecEndsACommandThatForks(t *testing.T) {
	t.Parallel()

	for range 5 {
		dir := t.TempDir()
		pidFile := filepath.Join(dir, "pid")

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)

		go func() {
			_, err := native.Engine{}.Exec(ctx, contract.Unit{Dir: dir}, nil,
				[]string{"sh", "-c", "echo $$ > " + pidFile + "; while :; do sleep 60 & done"},
				contract.Stdio{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard})
			done <- err
		}()

		pid := waitForPID(t, pidFile)

		// Let it fork for a while, so that the kill meets a fork.
		time.Sleep(100 * time.Millisecond)
		cancel()

		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-pid, syscall.SIGKILL)

			t.Fatal("a cancelled exec waited for output that a surviving child held open")
		}

		deadline := time.Now().Add(5 * time.Second)
		for groupAlive(pid) && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}

		if groupAlive(pid) {
			_ = syscall.Kill(-pid, syscall.SIGKILL)

			t.Fatal("a child forked while the group was killed survived the cancel")
		}
	}
}

// waitForPID reads the PID that a command wrote to file once it started.
func waitForPID(t *testing.T, file string) int {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)

		b, _ := os.ReadFile(file)
		if pid, _ := strconv.Atoi(strings.TrimSpace(string(b))); pid != 0 {
			return pid
		}
	}

	t.Fatal("the command did not start")

	return 0
}

// A recorded PID can be reused by an unrelated process after a reboot or a crash; Stop must never signal it.
func TestStopSendsNothingToAReusedPID(t *testing.T) {
	t.Parallel()

	u, h, pid := start(t, "sleep 60")
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })

	stale := contract.Handle{"pid": h["pid"], "start": "1"}

	if err := (native.Engine{}).Stop(t.Context(), u, stale); err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)

	if !groupAlive(pid) {
		t.Fatal("Stop signalled a process whose start time does not match the handle")
	}
}

// `pnpm run dev` waits while node does the work in a child, in a process group of its own; usage of the leader, or
// of its group alone, would show a busy dev server as idle.
func TestStatsCountWhatTheCommandStarted(t *testing.T) {
	t.Parallel()

	_, h, _ := startMoved(t, "yes")

	stats, err := native.Engine{}.Stats(t.Context(), "", []contract.Handle{h})
	if err != nil {
		t.Fatal(err)
	}

	// The waiting shell alone measures 0%, the busy child about 100% of a core, and as little as 10% while the tests
	// of every package load the machine; 1% tells them apart on a machine that busy.
	if got := stats[0]; got.CPU < 1 || got.Memory == 0 {
		t.Fatalf("got %+v, want the busy child's CPU and the group's memory", got)
	}
}
