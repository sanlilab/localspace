package ui_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofrs/flock"
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	lomcp "github.com/sanlilab/localspace/internal/modules/mcp"
	"github.com/sanlilab/localspace/internal/modules/ui"
)

// actAsLo is the environment variable that has the test binary run as lo with its arguments, for a test that needs a
// dashboard in a process of its own.
const actAsLo = "LO_TEST_ACT_AS_LO"

func TestMain(m *testing.M) {
	if os.Getenv(actAsLo) == "" {
		os.Exit(m.Run())
	}

	k, err := kernel.New(kernel.Options{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}, loModules()...)
	if err != nil {
		panic(err)
	}

	os.Exit(k.Run(context.Background(), os.Args[1:]))
}

// loModules are a lo with a dashboard and a core that does nothing.
func loModules(more ...kernel.Module) []kernel.Module {
	return append([]kernel.Module{
		config.Module{}, ui.Module{}, lomcp.Module{}, lingeringModule{ended: &atomic.Int32{}},
	}, more...)
}

// injectorModule gives a test the injector of its kernel.
type injectorModule struct{ injector *do.Injector }

func (injectorModule) Name() string { return "injector" }

func (m injectorModule) Register(r *kernel.Registrar) error {
	*m.injector = r.Injector()

	return nil
}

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

// A page starts work that outlives its request: a state change, which a closed tab must not stop halfway, and the
// usage samples it follows. When lo ui serve stops, that work ends as Ctrl-C ends a command, and the command returns
// only once it has ended, before the kernel closes the store.
func TestLoUIServeReturnsOnceTheWorkOfItsPagesHasEnded(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LOCALSPACE_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	var ended atomic.Int32

	started := make(chan struct{}, 4)

	k, err := kernel.New(kernel.Options{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard},
		config.Module{}, ui.Module{}, lomcp.Module{}, lingeringModule{ended: &ended, started: started})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	exit := make(chan int, 1)
	port := freePort(t)

	go func() { exit <- k.Run(ctx, []string{"ui", "serve", "--port", strconv.Itoa(port)}) }()

	waitForFile(t, filepath.Join(home, "ui.json"))

	token, err := os.ReadFile(filepath.Join(home, "ui.token"))
	if err != nil {
		t.Fatal(err)
	}

	client := signIn(t, port, string(token))

	go request(t, client, port, http.MethodGet, "/api/usage")
	go request(t, client, port, http.MethodPost, "/api/workspaces/shop/up")

	for range 2 {
		select {
		case <-started:
		case <-time.After(10 * time.Second):
			t.Fatal("the state change and the usage samples did not start")
		}
	}

	cancel()

	if code := <-exit; code != 0 {
		t.Fatalf("lo ui serve: exit %d", code)
	}

	if n := ended.Load(); n != 4 {
		t.Errorf("lo ui serve returned while %d of its 4 jobs still ran: background, state change, usage", 4-n)
	}
}

// lo ui opens the browser at a URL that signs it in. That URL is on the browser's command line, which other users of
// the machine can read on Linux (/proc/<pid>/cmdline), so it carries a one-time code that expires, not the install
// token, which never changes.
func TestLoUIOpensTheBrowserWithACodeNotTheToken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LOCALSPACE_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	bin := t.TempDir()
	opened := filepath.Join(bin, "opened")

	for _, browser := range []string{"open", "xdg-open"} {
		script := "#!/bin/sh\necho \"$@\" > " + opened + "\n"
		if err := os.WriteFile(filepath.Join(bin, browser), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	var ended atomic.Int32

	modules := []kernel.Module{config.Module{}, ui.Module{}, lomcp.Module{}, lingeringModule{ended: &ended}}

	server, err := kernel.New(kernel.Options{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard},
		modules...)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	exit := make(chan int, 1)
	port := freePort(t)

	go func() { exit <- server.Run(ctx, []string{"ui", "serve", "--port", strconv.Itoa(port)}) }()

	t.Cleanup(func() {
		cancel()
		<-exit
	})

	waitForFile(t, filepath.Join(home, "ui.json"))

	lo, err := kernel.New(kernel.Options{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard},
		modules...)
	if err != nil {
		t.Fatal(err)
	}

	if code := lo.Run(t.Context(), []string{"ui"}); code != 0 {
		t.Fatalf("lo ui: exit %d", code)
	}

	url, err := os.ReadFile(opened)
	if err != nil {
		t.Fatal(err)
	}

	token, err := os.ReadFile(filepath.Join(home, "ui.token"))
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(url), strings.TrimSpace(string(token))) {
		t.Fatalf("the browser got the install token: %s", url)
	}

	_, code, found := strings.Cut(strings.TrimSpace(string(url)), "#code=")
	if !found {
		t.Fatalf("the browser got no sign-in code: %s", url)
	}

	signInWith(t, port, `{"code":"`+code+`"}`)
}

// lo ui stop ends the lo ui serve of this home, which lo ui started in the background, and returns once it has
// ended. With none running it says so and starts none, as lo ui would.
func TestLoUIStopEndsTheServerAndStartsNone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LOCALSPACE_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	var ended atomic.Int32

	modules := []kernel.Module{config.Module{}, ui.Module{}, lomcp.Module{}, lingeringModule{ended: &ended}}
	lo := func(out io.Writer, args ...string) int {
		t.Helper()

		k, err := kernel.New(kernel.Options{Stdin: strings.NewReader(""), Stdout: out, Stderr: io.Discard}, modules...)
		if err != nil {
			t.Fatal(err)
		}

		return k.Run(t.Context(), args)
	}

	exit := make(chan int, 1)

	go func() { exit <- lo(io.Discard, "ui", "serve", "--port", strconv.Itoa(freePort(t))) }()

	waitForFile(t, filepath.Join(home, "ui.json"))

	var out strings.Builder
	if code := lo(&out, "ui", "stop"); code != 0 {
		t.Fatalf("lo ui stop: exit %d", code)
	}

	// The lock is what lo ui and lo ui serve read to know that a server runs.
	lock := flock.New(filepath.Join(home, "locks", "ui.lock"))
	if locked, err := lock.TryLock(); err != nil || !locked {
		t.Fatalf("lo ui stop returned while lo ui serve still held its lock: %v", err)
	}

	_ = lock.Unlock()

	select {
	case code := <-exit:
		if code != 0 {
			t.Fatalf("lo ui serve: exit %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("lo ui serve did not return after lo ui stop")
	}

	if !strings.Contains(out.String(), "stopped") {
		t.Errorf("lo ui stop said %q, want that it stopped the dashboard", out.String())
	}

	out.Reset()

	if code := lo(&out, "ui", "stop"); code != 0 {
		t.Fatalf("lo ui stop with nothing running: exit %d", code)
	}

	if !strings.Contains(out.String(), "not running") {
		t.Errorf("lo ui stop with nothing running said %q", out.String())
	}

	if _, err := os.Stat(filepath.Join(home, "ui.json")); err == nil {
		t.Error("lo ui stop started a dashboard")
	}
}

// lo self-update has the new lo serve in place of the dashboard that runs, on the port that its pages know. The new
// server is a process of its own: the command that asked for it can end with the old one, as in a terminal of the
// dashboard.
func TestTheDashboardRestartsWithAnotherLoOnTheSamePort(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LOCALSPACE_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv(actAsLo, "1")

	var injector do.Injector

	if _, err := kernel.New(kernel.Options{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard},
		loModules(injectorModule{injector: &injector})...); err != nil {
		t.Fatal(err)
	}

	dashboard := do.MustInvokeNamed[contract.Dashboard](injector, contract.DashboardService)

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	if ran, restartErr := dashboard.Restart(t.Context(), self); ran || restartErr != nil {
		t.Fatalf("Restart with none running = %v, %v; want none, and none started", ran, restartErr)
	}

	old := exec.Command(self, "ui", "serve", "--port", strconv.Itoa(freePort(t)))
	if err = old.Start(); err != nil {
		t.Fatal(err)
	}

	info := filepath.Join(home, "ui.json")
	waitForFile(t, info)

	before, err := os.ReadFile(info)
	if err != nil {
		t.Fatal(err)
	}

	ran, err := dashboard.Restart(t.Context(), self)
	if !ran || err != nil {
		t.Fatalf("Restart = %v, %v", ran, err)
	}

	t.Cleanup(func() {
		if _, stopErr := dashboard.Stop(context.WithoutCancel(t.Context())); stopErr != nil {
			t.Error(stopErr)
		}
	})

	if err = old.Wait(); err != nil {
		t.Errorf("the server before ended with %v", err)
	}

	after, err := os.ReadFile(info)
	if err != nil {
		t.Fatal(err)
	}

	port, _, _ := strings.Cut(string(before), ",")
	if string(before) == string(after) || !strings.HasPrefix(string(after), port) {
		t.Errorf("ui.json was %s and is %s, want another process on the same port", before, after)
	}
}

// signIn signs in to the dashboard on port with the install token, as lo ui does, and returns a client that
// carries the session.
func signIn(t *testing.T, port int, token string) *http.Client {
	t.Helper()

	return signInWith(t, port, `{"token":"`+strings.TrimSpace(token)+`"}`)
}

// signInWith signs in to the dashboard on port with sign-in, the JSON body of POST /api/session, and returns a
// client that carries the session.
func signInWith(t *testing.T, port int, signIn string) *http.Client {
	t.Helper()

	body := strings.NewReader(signIn)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, dashboard(port, "/api/session"), body)
	if err != nil {
		t.Fatal(err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	secret := sessionFrom(res)
	_ = res.Body.Close()

	if secret == "" {
		t.Fatalf("sign in: %s", res.Status)
	}

	return &http.Client{Transport: sessionTransport{secret: secret}}
}

// sessionTransport sends the session in its header, as the page does.
type sessionTransport struct{ secret string }

func (s sessionTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	withSession(s.secret)(r)

	return http.DefaultTransport.RoundTrip(r)
}

// request sends a request to the dashboard on port and reads the answer, until the server ends it.
func request(t *testing.T, client *http.Client, port int, method, path string) {
	t.Helper()

	ctx := context.WithoutCancel(t.Context())

	req, err := http.NewRequestWithContext(ctx, method, dashboard(port, path), strings.NewReader("{}"))
	if err != nil {
		t.Error(err)

		return
	}

	if res, doErr := client.Do(req); doErr == nil {
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
	}
}

func dashboard(port int, path string) string {
	return "http://127.0.0.1:" + strconv.Itoa(port) + path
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

	ended   *atomic.Int32
	started chan<- struct{}
}

// List answers the dashboard's reconcile, which runs every few seconds.
func (lingeringCore) List(context.Context) ([]contract.Workspace, error) { return nil, nil }

func (c lingeringCore) Up(ctx context.Context, _ contract.UpRequest) (contract.UpResult, error) {
	c.started <- struct{}{}
	c.linger(ctx)

	return contract.UpResult{}, ctx.Err()
}

func (c lingeringCore) Usage(ctx context.Context) (contract.Usage, error) {
	c.started <- struct{}{}
	c.linger(ctx)

	return contract.Usage{}, ctx.Err()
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
type lingeringModule struct {
	ended   *atomic.Int32
	started chan<- struct{}
}

func (lingeringModule) Name() string { return contract.CoreService }

func (m lingeringModule) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Core](
		r.Injector(),
		contract.CoreService,
		lingeringCore{ended: m.ended, started: m.started},
	)
	do.ProvideNamedValue[contract.Plugins](r.Injector(), contract.PluginsService, noPlugins{})

	return nil
}
