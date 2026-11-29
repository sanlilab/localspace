package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nxadm/tail"

	"github.com/sanlilab/localspace/internal/procgroup"
	"github.com/sanlilab/localspace/sdk"
)

const (
	// envOwner marks the apps localspace started, with <owner>/<unit>.
	envOwner = "LOCALSPACE_OWNER"
	keyID    = "id"
	shell    = "/bin/sh"
	// killTimeout is how long pm2 waits for the shim after its stop signal before SIGKILL, in ms: longer than the
	// shim's own stopWait.
	killTimeout = "15000"
	dirMode     = 0o700
	fileMode    = 0o600
)

// Engine implements [sdk.Engine] with the pm2 CLI. Its endpoint is the PM2_HOME of the daemon its units run under.
type Engine struct {
	// Shim is the binary pm2 runs every app through, `<Shim> shim <command>`: this plugin's own.
	Shim string
}

// entry is one app of `pm2 jlist`.
type entry struct {
	ID   int    `json:"pm_id"`
	Name string `json:"name"`
	// PID is 0 while the app does not run; a running app leads its own session and process group.
	PID int `json:"pid"`
	Env struct {
		Status string `json:"status"`
		Env    struct {
			Owner string `json:"LOCALSPACE_OWNER"`
		} `json:"env"`
	} `json:"pm2_env"`
}

// running reports whether pm2 keeps the app alive; "waiting restart" is a crashed app pm2 restarts after a delay.
func (e *entry) running() bool {
	switch e.Env.Status {
	case "online", "launching", "waiting restart":
		return true
	default:
		return false
	}
}

// appName is the pm2 name of u: ls-<owner>-<unit>, as the docker engine names containers.
func appName(u sdk.Unit) string { return "ls-" + u.Owner + "-" + u.Name }

func marker(u sdk.Unit) string { return u.Owner + "/" + u.Name }

func owns(e *entry, u sdk.Unit) bool {
	return e.Name == appName(u) && e.Env.Env.Owner == marker(u)
}

func notOurs(u sdk.Unit, e *entry) error {
	return &sdk.Error{Code: sdk.Conflict, Message: fmt.Sprintf(
		"pm2 app %d (%s) is not the unit localspace started (it lacks env %s=%s); left untouched",
		e.ID, e.Name, envOwner, marker(u))}
}

func unavailable(format string, a ...any) error {
	return &sdk.Error{Code: sdk.Unavailable, Message: fmt.Sprintf(format, a...)}
}

// Runs implements [sdk.Engine].
func (Engine) Runs() []sdk.RunKind { return []sdk.RunKind{sdk.RunProcess} }

// Endpoint implements [sdk.Engine]: the PM2_HOME pm2 uses, ~/.pm2 unless the environment says otherwise.
func (Engine) Endpoint(context.Context) (string, error) {
	if _, err := exec.LookPath("pm2"); err != nil {
		return "", unavailable("pm2 is not on PATH; install it with npm install -g pm2")
	}

	if h := os.Getenv("PM2_HOME"); h != "" {
		return h, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", unavailable("find the home directory: %v", err)
	}

	return filepath.Join(home, ".pm2"), nil
}

// HostAlias implements [sdk.Engine]: apps run on the host.
func (Engine) HostAlias() string { return "" }

// pm2 runs the pm2 CLI against the daemon of home and returns its standard output. env is added to its
// environment, which `pm2 start` gives the app.
func pm2(ctx context.Context, home string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "pm2", args...)
	cmd.Env = append(append(os.Environ(), "PM2_HOME="+home), env...)

	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pm2 %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}

	return stdout.String(), nil
}

// list returns the apps of the daemon of home, starting the daemon when it does not run.
func list(ctx context.Context, home string) ([]entry, error) {
	out, err := pm2(ctx, home, nil, "jlist")
	if err != nil {
		return nil, err
	}

	// A daemon that was not running prints that it started before the list, which is the last line.
	lines := strings.Split(strings.TrimSpace(out), "\n")

	var entries []entry
	if err = json.Unmarshal([]byte(lines[len(lines)-1]), &entries); err != nil {
		return nil, fmt.Errorf("read pm2 jlist: %w", err)
	}

	return entries, nil
}

// verify returns the app of h when it is still the one localspace started for u: nil when it is gone, a Conflict
// when it is someone else's. pm2 resets an app's created_at on restart and clears it once a crash loop makes it give
// up, so the name and the owner env identify the app, not its start time.
func verify(ctx context.Context, u sdk.Unit, h sdk.Handle) (*entry, error) {
	if h[keyID] == "" {
		return nil, nil //nolint:nilnil // never started
	}

	id, err := strconv.Atoi(h[keyID])
	if err != nil {
		return nil, &sdk.Error{Code: sdk.Invalid, Message: fmt.Sprintf("pm2 handle %v has no app id", h)}
	}

	entries, err := list(ctx, u.Endpoint)
	if err != nil {
		return nil, err
	}

	for i := range entries {
		if e := &entries[i]; e.ID == id {
			if !owns(e, u) {
				return nil, notOurs(u, e)
			}

			return e, nil
		}
	}

	return nil, nil //nolint:nilnil // gone is an answer, not a failure
}

// Start implements [sdk.Engine]: u.Command runs under sh in u.Dir, through this binary's shim, its output appended
// to u.LogFile. The core starts a unit only when its recorded handle no longer runs.
func (e Engine) Start(ctx context.Context, u sdk.Unit) (sdk.Handle, error) {
	if err := createLog(u.LogFile); err != nil {
		return nil, err
	}

	if err := replace(ctx, u); err != nil {
		return nil, err
	}

	if e.Shim == "" {
		return nil, unavailable("the pm2 engine has no shim binary")
	}

	args := []string{
		"start", e.Shim, "--name", appName(u), "--interpreter", "none", "--no-treekill", "--kill-timeout", killTimeout,
		"--output", u.LogFile, "--error", u.LogFile,
	}
	if u.Dir != "" {
		args = append(args, "--cwd", u.Dir)
	}

	env := make([]string, 0, len(u.Env)+1)
	for _, k := range slices.Sorted(maps.Keys(u.Env)) {
		env = append(env, k+"="+u.Env[k])
	}

	// Last, so that a service's own env cannot unmark it.
	env = append(env, envOwner+"="+marker(u))

	if _, err := pm2(ctx, u.Endpoint, env, append(args, "--", shimArg, u.Command)...); err != nil {
		return nil, fmt.Errorf("start %s: %w", u.Name, err)
	}

	entries, err := list(ctx, u.Endpoint)
	if err != nil {
		return nil, err
	}

	for i := range entries {
		if owns(&entries[i], u) {
			return sdk.Handle{keyID: strconv.Itoa(entries[i].ID)}, nil
		}
	}

	return nil, unavailable("pm2 started %s but does not list it", appName(u))
}

// createLog creates the log file pm2 appends to, readable by the user only.
func createLog(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, fileMode)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}

	return f.Close()
}

// replace deletes the apps a previous start of u left under its name, refusing one localspace did not start.
func replace(ctx context.Context, u sdk.Unit) error {
	entries, err := list(ctx, u.Endpoint)
	if err != nil {
		return err
	}

	for i := range entries {
		e := &entries[i]
		if e.Name != appName(u) {
			continue
		}

		if !owns(e, u) {
			return notOurs(u, e)
		}

		if _, err = pm2(ctx, u.Endpoint, nil, "delete", strconv.Itoa(e.ID)); err != nil {
			return err
		}
	}

	return nil
}

// Status implements [sdk.Engine]. An app pm2 gave up restarting ("errored") has exited.
func (Engine) Status(ctx context.Context, u sdk.Unit, h sdk.Handle) (string, error) {
	e, err := verify(ctx, u, h)

	switch {
	case err != nil:
		return "", err
	case e == nil:
		return sdk.UnitMissing, nil
	case e.running():
		return sdk.UnitRunning, nil
	default:
		return sdk.UnitExited, nil
	}
}

// Stop implements [sdk.Engine]: pm2 signals the shim, which ends the command's whole process group as the native
// engine does (SIGTERM, SIGKILL after 10 s), and stops restarting the app.
func (Engine) Stop(ctx context.Context, u sdk.Unit, h sdk.Handle) error {
	e, err := verify(ctx, u, h)
	if err != nil || e == nil || !e.running() {
		return err
	}

	_, err = pm2(ctx, u.Endpoint, nil, "stop", strconv.Itoa(e.ID))

	return err
}

// Remove implements [sdk.Engine]: the app leaves pm2's list.
func (Engine) Remove(ctx context.Context, u sdk.Unit, h sdk.Handle) error {
	e, err := verify(ctx, u, h)
	if err != nil || e == nil {
		return err
	}

	_, err = pm2(ctx, u.Endpoint, nil, "delete", strconv.Itoa(e.ID))

	return err
}

// Logs implements [sdk.Engine]: the log file the app appends to, as the native engine's.
func (Engine) Logs(ctx context.Context, u sdk.Unit, _ sdk.Handle, follow bool, w io.Writer) error {
	t, err := tail.TailFile(u.LogFile, tail.Config{
		Follow: follow, ReOpen: follow, MustExist: !follow, Logger: tail.DiscardingLogger,
	})
	if err != nil {
		return &sdk.Error{Code: sdk.NotFound, Message: fmt.Sprintf("%s has no log yet: %v", u.Name, err)}
	}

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
				return fmt.Errorf("read %s: %w", u.LogFile, line.Err)
			}

			if _, err = fmt.Fprintln(w, line.Text); err != nil {
				return fmt.Errorf("write the log of %s: %w", u.Name, err)
			}
		}
	}
}

// Exec implements [sdk.Engine]: argv runs on the host in the service's directory with its env, as the native
// engine's; pm2 has no part in it. Its whole process group ends with ctx, as the contract asks.
func (Engine) Exec(ctx context.Context, u sdk.Unit, _ sdk.Handle, argv []string, stdio sdk.Stdio) (int, error) {
	if len(argv) == 0 {
		return 0, &sdk.Error{Code: sdk.Invalid, Message: "no command to run"}
	}

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // G204: the user's own command.
	cmd.Dir = u.Dir
	cmd.Env = os.Environ()

	for _, k := range slices.Sorted(maps.Keys(u.Env)) {
		cmd.Env = append(cmd.Env, k+"="+u.Env[k])
	}

	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdio.In, stdio.Out, stdio.Err
	sdk.EndGroupOnCancel(cmd)

	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), nil
	}

	if err != nil {
		return 0, fmt.Errorf("run %s: %w", argv[0], err)
	}

	return 0, nil
}

// Stats implements [sdk.Stater]: each running app is its whole process group, as under the native engine.
func (Engine) Stats(ctx context.Context, endpoint string, handles []sdk.Handle) (map[int]sdk.Stats, error) {
	entries, err := list(ctx, endpoint)
	if err != nil {
		return nil, err
	}

	byID := map[string]*entry{}
	for i := range entries {
		byID[strconv.Itoa(entries[i].ID)] = &entries[i]
	}

	groups := map[int]int{} // pgid → handle index
	pgids := []int{}

	for i, h := range handles {
		if e := byID[h[keyID]]; e != nil && e.running() && e.PID > 0 {
			groups[e.PID] = i
			pgids = append(pgids, e.PID)
		}
	}

	usage, err := procgroup.Measure(ctx, pgids)

	out := map[int]sdk.Stats{}
	for pgid, u := range usage {
		out[groups[pgid]] = sdk.Stats{CPU: u.CPU, Memory: u.Memory}
	}

	return out, err
}

// Capacity implements [sdk.Stater]: apps share the host's CPUs and memory.
func (Engine) Capacity(context.Context, string) (sdk.Capacity, error) { return sdk.Capacity{}, nil }

// EnsureVolume implements [sdk.Engine].
func (Engine) EnsureVolume(context.Context, string, string, string) (bool, error) {
	return false, &sdk.Error{Code: sdk.Invalid, Message: "the pm2 engine runs no containers"}
}

// RemoveVolume implements [sdk.Engine].
func (Engine) RemoveVolume(context.Context, string, string, string) error {
	return &sdk.Error{Code: sdk.Invalid, Message: "the pm2 engine has no volumes"}
}

// RemoveOwner implements [sdk.Engine]: apps own no networks or volumes.
func (Engine) RemoveOwner(context.Context, string, string) error { return nil }
