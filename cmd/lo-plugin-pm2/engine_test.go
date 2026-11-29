//go:build integration && unix

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/procgroup"
	"github.com/sanlilab/localspace/sdk"
)

// pm2Home returns a PM2_HOME of its own, whose daemon is killed after the test.
func pm2Home(t *testing.T) string {
	t.Helper()

	if _, err := exec.LookPath("pm2"); err != nil {
		t.Skip("pm2 is not on PATH")
	}

	// pm2's sockets live in PM2_HOME, and a socket path must fit in 104 bytes on macOS, which t.TempDir() often
	// does not.
	dir, err := os.MkdirTemp("/tmp", "lo-pm2-") //nolint:usetesting // see above
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, _ = pm2(context.WithoutCancel(t.Context()), dir, nil, "kill")
		_ = os.RemoveAll(dir)
	})

	return dir
}

// testEngine builds the plugin, whose binary pm2 runs every app through.
func testEngine(t *testing.T) Engine {
	t.Helper()

	bin := filepath.Join(t.TempDir(), "lo-plugin-pm2")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build the plugin: %v\n%s", err, out)
	}

	return Engine{Shim: bin}
}

func testUnit(t *testing.T, home, command string) sdk.Unit {
	t.Helper()

	dir := t.TempDir()

	return sdk.Unit{
		Owner: "ws", Name: "web", Endpoint: home, Dir: dir, Command: command,
		Env: map[string]string{"GREETING": "hi"}, LogFile: filepath.Join(dir, "logs", "web.log"),
	}
}

func waitStatus(t *testing.T, u sdk.Unit, h sdk.Handle, want string) {
	t.Helper()

	var got string

	var err error

	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if got, err = (Engine{}).Status(t.Context(), u, h); err != nil || got == want {
			break
		}
	}

	if err != nil || got != want {
		t.Fatalf("status: %q, %v; want %q", got, err, want)
	}
}

// The first call to a new daemon prints its start before the list; the app gets the unit's env and directory; usage
// counts the busy child, not only the shell pm2 started; and stopping ends a `&` background job, which ignores pm2's
// SIGINT, at once rather than at pm2's SIGKILL.
func TestAppRunsIsMeasuredStopsAndIsRemoved(t *testing.T) {
	t.Parallel()

	engine := testEngine(t)
	u := testUnit(t, pm2Home(t), `echo "$GREETING from $PWD"; yes > /dev/null & sleep 60`)

	h, err := engine.Start(t.Context(), u)
	if err != nil {
		t.Fatal(err)
	}

	waitStatus(t, u, h, sdk.UnitRunning)

	stats, err := engine.Stats(t.Context(), u.Endpoint, []sdk.Handle{h})
	// As in the native engine's test: the idle shim and shell measure about 0%, the busy child far more.
	if got := stats[0]; err != nil || got.CPU < 20 || got.Memory == 0 {
		t.Errorf("stats: %+v, %v; want the busy child's CPU and the group's memory", got, err)
	}

	if log, _ := os.ReadFile(u.LogFile); !strings.Contains(string(log), "hi from "+u.Dir) {
		t.Errorf("log %q lacks the unit's env and directory", log)
	}

	app, err := verify(t.Context(), u, h)
	if err != nil || app == nil {
		t.Fatalf("verify: %v, %v", app, err)
	}

	start := time.Now()

	if err = engine.Stop(t.Context(), u, h); err != nil {
		t.Fatal(err)
	}

	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("stop took %s; the background job waited for SIGKILL", took)
	}

	if left, _ := procgroup.Members(t.Context(), app.PID); len(left) > 0 {
		t.Errorf("processes %v of the app's group outlived Stop", left)
	}

	waitStatus(t, u, h, sdk.UnitExited)

	if err = engine.Remove(t.Context(), u, h); err != nil {
		t.Fatal(err)
	}

	waitStatus(t, u, h, sdk.UnitMissing)
}

// A pm2 app of the user's that happens to carry a unit's name is never replaced, stopped or removed.
func TestAnAppLocalspaceDidNotStartIsLeftAlone(t *testing.T) {
	t.Parallel()

	u := testUnit(t, pm2Home(t), "sleep 60")

	if _, err := pm2(t.Context(), u.Endpoint, nil,
		"start", shell, "--name", appName(u), "--interpreter", "none", "--", "-c", "sleep 60"); err != nil {
		t.Fatal(err)
	}

	if _, err := testEngine(t).Start(t.Context(), u); !isConflict(err) {
		t.Fatalf("start over the user's app: got %v, want a conflict", err)
	}

	entries, err := list(t.Context(), u.Endpoint)
	if err != nil || len(entries) != 1 {
		t.Fatalf("list: %v, %v", entries, err)
	}

	theirs := sdk.Handle{keyID: "0"}
	if err = (Engine{}).Stop(t.Context(), u, theirs); !isConflict(err) {
		t.Fatalf("stop the user's app: got %v, want a conflict", err)
	}

	if entries, err = list(t.Context(), u.Endpoint); err != nil || !entries[0].running() {
		t.Fatalf("the user's app no longer runs: %v, %v", entries, err)
	}
}

// pm2 clears an app's created_at once it gives up restarting it, so a handle checked against the start time would
// turn a crashed service into a conflict instead of an exited one.
func TestACrashLoopReadsAsExited(t *testing.T) {
	t.Parallel()

	u := testUnit(t, pm2Home(t), "exit 1")

	h, err := testEngine(t).Start(t.Context(), u)
	if err != nil {
		t.Fatal(err)
	}

	// Between restarts pm2 shows the app stopped for a moment; wait until it gave up.
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if entries, listErr := list(t.Context(), u.Endpoint); listErr == nil && entries[0].Env.Status == "errored" {
			break
		}
	}

	if got, statusErr := (Engine{}).Status(t.Context(), u, h); statusErr != nil || got != sdk.UnitExited {
		t.Fatalf("status of an app pm2 gave up on: %q, %v; want exited", got, statusErr)
	}
}

func isConflict(err error) bool {
	e, ok := errors.AsType[*sdk.Error](err)

	return ok && e.Code == sdk.Conflict
}
