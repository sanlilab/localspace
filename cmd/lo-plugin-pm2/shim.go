package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/sanlilab/localspace/internal/procgroup"
)

const (
	// shimArg makes the plugin binary run as the shim: lo-plugin-pm2 shim <command>.
	shimArg = "shim"
	// stopWait is how long the shim waits for the command's process group after SIGTERM before SIGKILL, as the
	// native engine does; pm2's kill timeout is longer, so that it does not cut the wait short.
	stopWait = 10 * time.Second
	stopPoll = 100 * time.Millisecond
	// exitStartFailed is the shell's code for a command it could not run.
	exitStartFailed = 127
	exitSignalBase  = 128
)

// shim runs command under sh as the app pm2 starts, and returns its exit code. pm2 starts every app as the leader
// of its own session and process group, and stops it with its daemon's signal, SIGINT unless PM2_KILL_SIGNAL said
// otherwise, which a shell's `&` background jobs ignore. With --no-treekill pm2 signals the shim alone, and the shim
// stops the command as the native engine stops a process: SIGTERM to the whole group, SIGKILL to what is left after
// 10 s.
func shim(command string) int {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	cmd := exec.Command(shell, "-c", command) //nolint:gosec,noctx // G204: the template's command is meant to run.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	if err := cmd.Start(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "lo-plugin-pm2: start %s: %v\n", shell, err)

		return exitStartFailed
	}

	done := make(chan struct{})

	go func() {
		_ = cmd.Wait()

		close(done)
	}()

	select {
	case <-done:
	case <-signals:
		stopGroup(done)
		<-done
	}

	return exitCode(cmd.ProcessState)
}

// stopGroup sends SIGTERM to the shim's process group, which the shim itself ignores now, waits until the command
// exited and no other process of the group is left, and sends SIGKILL to those still there after stopWait.
func stopGroup(done <-chan struct{}) {
	pgid, self := syscall.Getpgrp(), os.Getpid()
	_ = syscall.Kill(-pgid, syscall.SIGTERM)

	ctx := context.Background()
	others := func() []int {
		pids, err := procgroup.Members(ctx, pgid)
		if err != nil {
			return nil
		}

		return slices.DeleteFunc(pids, func(pid int) bool { return pid == self })
	}

	for deadline := time.Now().Add(stopWait); time.Now().Before(deadline); time.Sleep(stopPoll) {
		select {
		case <-done:
			if len(others()) == 0 {
				return
			}
		default:
		}
	}

	for _, pid := range others() {
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			_, _ = fmt.Fprintf(os.Stderr, "lo-plugin-pm2: kill %d: %v\n", pid, err)
		}
	}
}

// exitCode is the command's exit code, or 128 plus the signal that ended it, as a shell reports it.
func exitCode(s *os.ProcessState) int {
	if ws, ok := s.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return exitSignalBase + int(ws.Signal())
	}

	return s.ExitCode()
}
