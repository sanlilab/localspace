package native_test

import (
	"errors"
	"path/filepath"
	"strconv"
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

// `pnpm run dev` is a shell that waits while node does the work in a child; usage of the leader alone would show a
// busy dev server as idle.
func TestStatsCountTheWholeProcessGroup(t *testing.T) {
	t.Parallel()

	u, h, pid := start(t, "yes > /dev/null & sleep 60")
	t.Cleanup(func() { _ = (native.Engine{}).Stop(t.Context(), u, h); _ = syscall.Kill(-pid, syscall.SIGKILL) })

	stats, err := native.Engine{}.Stats(t.Context(), "", []contract.Handle{h})
	if err != nil {
		t.Fatal(err)
	}

	// The waiting shell alone measures about 0%, the busy child about 100% of a core, less while the test suite
	// loads the machine; 20% tells them apart without depending on a free core.
	if got := stats[0]; got.CPU < 20 || got.Memory == 0 {
		t.Fatalf("got %+v, want the busy child's CPU and the group's memory", got)
	}
}
