package procgroup_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/process"

	"github.com/sanlilab/localspace/internal/procgroup"
)

// The test binary runs itself as the processes of a command, the role in roleEnv: a leader that runs a parent and
// waits, and a parent that starts a sleeper, writes its PID to the file in pidFileEnv and exits.
const (
	roleEnv    = "PROCGROUP_TEST_ROLE"
	pidFileEnv = "PROCGROUP_TEST_PID_FILE"
	lifetime   = time.Minute
)

func TestMain(m *testing.M) {
	switch os.Getenv(roleEnv) {
	case "leader":
		if err := self("parent").Run(); err != nil {
			os.Exit(1)
		}

		time.Sleep(lifetime)
	case "parent":
		sleeper := self("sleeper")
		if err := sleeper.Start(); err != nil {
			os.Exit(1)
		}

		if err := os.WriteFile(os.Getenv(pidFileEnv), []byte(strconv.Itoa(sleeper.Process.Pid)), 0o600); err != nil {
			os.Exit(1)
		}
	case "sleeper":
		time.Sleep(lifetime)
	default:
		os.Exit(m.Run())
	}
}

func self(role string) *exec.Cmd {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), roleEnv+"="+role)

	return cmd
}

func alive(t *testing.T, pid int) bool {
	t.Helper()

	ok, err := process.PidExistsWithContext(t.Context(), int32(pid))
	if err != nil {
		t.Fatal(err)
	}

	return ok
}

// A process whose parent exited is still the command's: pnpm's script runner can exit and leave `next dev` holding
// its port. On Windows only the job the command runs in links that process to it.
func TestStopEndsAProcessWhoseParentExited(t *testing.T) {
	t.Parallel()

	pidFile := filepath.Join(t.TempDir(), "sleeper")

	leader := self("leader")
	leader.Env = append(leader.Env, pidFileEnv+"="+pidFile)

	if err := procgroup.Start(leader); err != nil {
		t.Fatal(err)
	}

	go func() { _ = leader.Wait() }()

	t.Cleanup(func() { _ = leader.Process.Kill() })

	var sleeper int

	for deadline := time.Now().Add(10 * time.Second); sleeper == 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the parent did not start the sleeper")
		}

		b, _ := os.ReadFile(pidFile)
		sleeper, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}

	t.Cleanup(func() {
		if p, err := os.FindProcess(sleeper); err == nil {
			_ = p.Kill()
		}
	})

	if err := procgroup.Stop(t.Context(), leader.Process.Pid, 0, 5*time.Second, 50*time.Millisecond); err != nil {
		t.Fatal(err)
	}

	// The sleeper's new parent reaps it a moment after it ends (Unix).
	for deadline := time.Now().Add(5 * time.Second); alive(t, sleeper) && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
	}

	if alive(t, sleeper) {
		t.Error("Stop left running a process whose parent had exited")
	}
}
