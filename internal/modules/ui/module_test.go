package ui_test

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	lomcp "github.com/sanlilab/localspace/internal/modules/mcp"
	"github.com/sanlilab/localspace/internal/modules/ui"
)

// lo ui serve records usage and supervises in the background while the dashboard runs. When it stops, the command
// returns, and the kernel then shuts down what the command built, the store among them. A record or a supervisor's
// tick still running would write to a closed store, so lo ui serve returns only once that work has ended.
func TestLoUIServeReturnsOnceItsBackgroundWorkHasEnded(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LOCALSPACE_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	var ended atomic.Int32

	k, err := kernel.New(kernel.Options{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard},
		config.Module{}, ui.Module{}, lomcp.Module{}, lingeringModule{ended: &ended})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	exit := make(chan int, 1)

	go func() { exit <- k.Run(ctx, []string{"ui", "serve", "--port", strconv.Itoa(freePort(t))}) }()

	// The server writes ui.json once it listens, and starts its background work right after.
	waitForFile(t, filepath.Join(home, "ui.json"))
	cancel()

	if code := <-exit; code != 0 {
		t.Fatalf("lo ui serve: exit %d", code)
	}

	if n := ended.Load(); n != 2 {
		t.Errorf("lo ui serve returned while %d of its 2 background jobs still ran", 2-n)
	}
}

func freePort(t *testing.T) int {
	t.Helper()

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	return port
}

func waitForFile(t *testing.T, file string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(file); err == nil {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("%s did not appear", file)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// lingeringCore is a core whose usage record and supervisor end a moment after the command lets them go, as one
// that finishes its write does.
type lingeringCore struct {
	contract.Core

	ended *atomic.Int32
}

func (c lingeringCore) RecordUsage(ctx context.Context) error {
	c.linger(ctx)

	return nil
}

func (c lingeringCore) Supervise(ctx context.Context) error {
	c.linger(ctx)

	return nil
}

func (c lingeringCore) linger(ctx context.Context) {
	<-ctx.Done()
	time.Sleep(50 * time.Millisecond)
	c.ended.Add(1)
}

// noPlugins is a plugin host with nothing installed; the server only needs it to exist.
type noPlugins struct{ contract.Plugins }

// lingeringModule provides lingeringCore as the core, and a plugin host.
type lingeringModule struct{ ended *atomic.Int32 }

func (lingeringModule) Name() string { return contract.CoreService }

func (m lingeringModule) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Core](r.Injector(), contract.CoreService, lingeringCore{ended: m.ended})
	do.ProvideNamedValue[contract.Plugins](r.Injector(), contract.PluginsService, noPlugins{})

	return nil
}
