// Package native is the built-in engine for run: process services: each runs detached in its own process group,
// its output appended to a log file, and is identified by PID and start time so that a reused PID is never
// signalled.
package native

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/nxadm/tail"
	"github.com/samber/do/v2"
	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/term"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the engine is provided under.
const ServiceName = "engine.native"

const (
	shell       = "/bin/sh"
	stopTimeout = 10 * time.Second
	stopPoll    = 200 * time.Millisecond
	dirMode     = 0o700
	fileMode    = 0o600
	keyPID      = "pid"
	keyStart    = "start"
)

// Module plugs the engine into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides the engine and its doctor check.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Engine](r.Injector(), ServiceName, Engine{})

	r.Check("shell", func(context.Context, do.Injector) error {
		if _, err := os.Stat(shell); err != nil {
			return fmt.Errorf("%s is needed to run process services: %w", shell, err)
		}

		return nil
	})

	return nil
}

// Engine implements [contract.Engine] for host processes.
type Engine struct{}

// Runs implements [contract.Engine].
func (Engine) Runs() []contract.RunKind { return []contract.RunKind{contract.RunProcess} }

// Endpoint implements [contract.Engine]: processes run on this machine.
func (Engine) Endpoint(context.Context) (string, error) { return "", nil }

// HostAlias implements [contract.Engine]: processes are on the host already.
func (Engine) HostAlias() string { return "" }

// Start implements [contract.Engine]. The core starts a unit only when its recorded handle no longer runs.
func (Engine) Start(ctx context.Context, u contract.Unit) (contract.Handle, error) {
	if err := os.MkdirAll(filepath.Dir(u.LogFile), dirMode); err != nil {
		return nil, fmt.Errorf("create %s: %w", filepath.Dir(u.LogFile), err)
	}

	log, err := os.OpenFile(u.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, fileMode)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", u.LogFile, err)
	}

	defer func() { _ = log.Close() }()

	// The process outlives this command, so it must not be tied to ctx.
	cmd := exec.Command(shell, "-c", u.Command) //nolint:gosec,noctx // G204: the template's command is meant to run.
	cmd.Dir = u.Dir
	cmd.Env = environ(u.Env)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err = cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", u.Name, err)
	}

	// Reap the process if it exits while lo still runs; after lo exits, init does.
	go func() { _ = cmd.Wait() }()

	created, err := createTime(ctx, cmd.Process.Pid)
	if err != nil {
		return nil, fmt.Errorf("read the start time of %s: %w", u.Name, err)
	}

	return contract.Handle{keyPID: strconv.Itoa(cmd.Process.Pid), keyStart: strconv.FormatInt(created, 10)}, nil
}

func environ(env map[string]string) []string {
	out := os.Environ()
	for _, k := range slices.Sorted(maps.Keys(env)) {
		out = append(out, k+"="+env[k])
	}

	return out
}

func createTime(ctx context.Context, pid int) (int64, error) {
	p, err := process.NewProcessWithContext(ctx, int32(pid)) //nolint:gosec // G115: PIDs fit in int32.
	if err != nil {
		return 0, fmt.Errorf("find process %d: %w", pid, err)
	}

	created, err := p.CreateTimeWithContext(ctx)
	if err != nil {
		return 0, fmt.Errorf("read process %d: %w", pid, err)
	}

	return created, nil
}

// matches reports whether h's process is alive, still the one localspace started, and leads its process group.
func matches(ctx context.Context, h contract.Handle) (int, bool) {
	pid, err := strconv.Atoi(h[keyPID])
	if err != nil || pid <= 0 {
		return 0, false
	}

	want, err := strconv.ParseInt(h[keyStart], 10, 64)
	if err != nil {
		return 0, false
	}

	p, err := process.NewProcessWithContext(ctx, int32(pid)) //nolint:gosec // G115: PIDs fit in int32.
	if err != nil {
		return 0, false
	}

	if status, statusErr := p.StatusWithContext(ctx); statusErr == nil && slices.Contains(status, process.Zombie) {
		return 0, false
	}

	created, err := p.CreateTimeWithContext(ctx)
	if err != nil || created != want {
		return 0, false
	}

	if pgid, pgErr := syscall.Getpgid(pid); pgErr != nil || pgid != pid {
		return 0, false
	}

	return pid, true
}

// Status implements [contract.Engine].
func (Engine) Status(ctx context.Context, _ contract.Unit, h contract.Handle) (string, error) {
	if _, ok := matches(ctx, h); ok {
		return contract.UnitRunning, nil
	}

	return contract.UnitExited, nil
}

// Stop implements [contract.Engine]: SIGTERM to the process group, SIGKILL after 10 s. A handle that no longer
// matches its process gets no signal at all.
func (Engine) Stop(ctx context.Context, _ contract.Unit, h contract.Handle) error {
	pid, ok := matches(ctx, h)
	if !ok {
		return nil
	}

	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("stop process group %d: %w", pid, err)
	}

	deadline := time.Now().Add(stopTimeout)
	for time.Now().Before(deadline) {
		if errors.Is(syscall.Kill(-pid, 0), syscall.ESRCH) {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("stop process group %d: %w", pid, ctx.Err())
		case <-time.After(stopPoll):
		}
	}

	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("kill process group %d: %w", pid, err)
	}

	return nil
}

// Remove implements [contract.Engine]: a process leaves nothing behind once stopped.
func (e Engine) Remove(ctx context.Context, u contract.Unit, h contract.Handle) error {
	return e.Stop(ctx, u, h)
}

// Logs implements [contract.Engine].
func (Engine) Logs(ctx context.Context, u contract.Unit, _ contract.Handle, follow bool, w io.Writer) error {
	t, err := tail.TailFile(u.LogFile, tail.Config{
		Follow: follow, ReOpen: follow, MustExist: !follow, Logger: tail.DiscardingLogger,
	})
	if err != nil {
		return contract.Errorf(contract.NotFound, "%s has no log yet: %w", u.Name, err)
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
				return err
			}
		}
	}
}

// execWaitDelay is how long a cancelled exec waits for its output to close after its process group was killed:
// a process that left the group may hold the pipes open.
const execWaitDelay = 5 * time.Second

// Exec implements [contract.Engine]: argv runs in the service's directory with its env. Without a terminal, as for
// an agent through lo mcp, it runs in its own process group, killed whole when ctx ends: killing the command alone
// would leave what it started, such as a test runner's workers, running. On a terminal it stays in the terminal's
// foreground group, so an interactive shell keeps its input and Ctrl-C reaches every process.
func (Engine) Exec(
	ctx context.Context,
	u contract.Unit,
	_ contract.Handle,
	argv []string,
	stdio contract.Stdio,
) (int, error) {
	if len(argv) == 0 {
		return 0, contract.Errorf(contract.Invalid, "no command to run")
	}

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // G204: the user's own command.
	cmd.Dir = u.Dir
	cmd.Env = environ(u.Env)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdio.In, stdio.Out, stdio.Err

	if in, ok := stdio.In.(*os.File); !ok || !term.IsTerminal(int(in.Fd())) {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = execWaitDelay
	}

	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), nil
	}

	if err != nil {
		return 0, fmt.Errorf("run %s: %w", argv[0], err)
	}

	return 0, nil
}

// RunOnce implements [contract.Engine].
func (Engine) RunOnce(context.Context, contract.Unit, []string, io.Reader) (string, error) {
	return "", contract.Errorf(contract.Invalid, "the native engine runs no containers")
}

// EnsureVolume implements [contract.Engine].
func (Engine) EnsureVolume(context.Context, string, string, string) (bool, error) {
	return false, contract.Errorf(contract.Invalid, "the native engine runs no containers")
}

// RemoveOwner implements [contract.Engine]: processes own no networks or volumes.
func (Engine) RemoveOwner(context.Context, string, string) error { return nil }

// RemoveVolume implements [contract.Engine].
func (Engine) RemoveVolume(context.Context, string, string, string) error {
	return contract.Errorf(contract.Invalid, "the native engine has no volumes")
}
