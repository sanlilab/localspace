package ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/hostproc"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/procgroup"
)

// ServiceName is the module's name.
const ServiceName = "ui"

const (
	tokenBytes      = 32
	fileMode        = 0o600
	dirMode         = 0o700
	reconcilePeriod = 5 * time.Second
	shutdownWait    = 5 * time.Second
	startWait       = 10 * time.Second
	headerTimeout   = 10 * time.Second
	pollStart       = 100 * time.Millisecond
)

// Module plugs the dashboard into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register adds `lo ui` and its subcommands, and provides the [contract.Dashboard] that `lo stop` stops and
// `lo self-update` restarts.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Dashboard](r.Injector(), contract.DashboardService, dashboard{i: r.Injector()})
	r.Command(uiCommand(r.Injector()))

	return nil
}

// running is <home>/ui.json, what `lo ui` reads to find the server.
type running struct {
	Port int `json:"port"`
	PID  int `json:"pid"`
}

// opened is what `lo ui` reports.
type opened struct {
	URL string `json:"url"`
}

func uiCommand(i do.Injector) *cobra.Command {
	var (
		port    int
		replace bool
	)

	cmd := &cobra.Command{
		Use:   "ui",
		Short: "Open the web dashboard, and start lo ui serve if it is not running",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (opened, error) { return open(cmd.Context(), i, port) },
			func(w io.Writer, o opened) error {
				_, err := fmt.Fprintf(w, "dashboard: %s\n", o.URL)

				return err
			},
		),
	}

	serve := &cobra.Command{
		Use:   "serve",
		Short: "Serve the web dashboard and its API on 127.0.0.1 until stopped",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if replace {
				if _, err := (dashboard{i: i}).Stop(cmd.Context()); err != nil {
					return err
				}
			}

			return serve(cmd, i, port)
		},
	}
	serve.Flags().BoolVar(&replace, replaceFlag, false, "first stop the lo ui serve that runs")
	_ = serve.Flags().MarkHidden(replaceFlag)

	cmd.PersistentFlags().IntVar(&port, "port", 0, "the port on 127.0.0.1 (default: ui.port of config.yaml, or 7090)")
	cmd.AddCommand(serve, stopCommand(i), codeCommand(i, &port), sessionsCommand(i, &port), tokenCommand(i, &port))

	return cmd
}

// paths are the files the server and lo ui share.
type paths struct {
	lock, info, token, sessions, log string
}

func filesOf(home string) paths {
	return paths{
		lock:     filepath.Join(home, "locks", "ui.lock"),
		info:     filepath.Join(home, "ui.json"),
		token:    filepath.Join(home, "ui.token"),
		sessions: filepath.Join(home, "ui-sessions.json"),
		log:      filepath.Join(home, "logs", "ui.log"),
	}
}

// uiSettings are the ui settings of config.yaml, with --port in place of ui.port when given.
func uiSettings(i do.Injector, flagPort int) (config.UISettings, error) {
	settings, err := config.LiveOf(i)
	if err != nil {
		return config.UISettings{}, err
	}

	ui := settings.Get().UI
	if flagPort != 0 {
		ui.Port = flagPort
	}

	return ui, nil
}

// ensureToken returns the per-install token, creating it readable by the user only.
func ensureToken(file string) (string, error) {
	if b, err := os.ReadFile(file); err == nil && len(b) > 0 {
		return strings.TrimSpace(string(b)), nil
	}

	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate the dashboard token: %w", err)
	}

	token := hex.EncodeToString(b)
	if err := os.WriteFile(file, []byte(token), fileMode); err != nil {
		return "", fmt.Errorf("write %s: %w", file, err)
	}

	return token, nil
}

// serve runs the dashboard until the command's context ends: one server per home, held by a lock.
func serve(cmd *cobra.Command, i do.Injector, flagPort int) error {
	set, err := uiSettings(i, flagPort)
	if err != nil {
		return err
	}

	port := set.Port

	home, err := config.EnsureHomeOf(i)
	if err != nil {
		return err
	}

	files := filesOf(home)
	if err = os.MkdirAll(filepath.Dir(files.lock), dirMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(files.lock), err)
	}

	lock := flock.New(files.lock)
	if locked, lockErr := lock.TryLock(); lockErr != nil || !locked {
		return contract.Errorf(contract.Conflict, "lo ui serve is already running; lo ui opens it")
	}

	defer func() { _ = lock.Unlock() }()

	token, err := ensureToken(files.token)
	if err != nil {
		return err
	}

	o, err := services(i)
	if err != nil {
		return err
	}

	o.Port, o.Hosts, o.Token, o.Dist = port, set.Hosts, token, dashboardDist()
	o.TokenFile, o.SessionsFile = files.token, files.sessions

	if o.Updates, err = updatesOf(i, home, o.Plugins); err != nil {
		return err
	}

	live, err := config.LiveOf(i)
	if err != nil {
		return err
	}

	var lc net.ListenConfig

	ln, err := lc.Listen(cmd.Context(), "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return contract.Errorf(contract.Unavailable, "listen on 127.0.0.1:%d: %w", port, err)
	}

	info, err := json.Marshal(running{Port: port, PID: os.Getpid()})
	if err != nil {
		return fmt.Errorf("encode %s: %w", files.info, err)
	}

	// lo ui reads the file while this server holds the lock, so it must never see half of it.
	if err = replaceFile(files.info, info); err != nil {
		return err
	}

	defer func() { _ = os.Remove(files.info) }()

	return run(cmd, o, ln, files.info, func(ctx context.Context) {
		lookForUpdates(ctx, live, home, o.Updates.Version)
	})
}

// run serves the dashboard on ln until the command's context ends, then stops it, removing info for lo ui first.
// Meanwhile look looks for a newer release.
func run(cmd *cobra.Command, o Options, ln net.Listener, info string, look func(context.Context)) error {
	// The server's context: the requests, what the pages started and the background work all end with it.
	ctx, stop := context.WithCancel(cmd.Context())
	o.Context, o.Stop = ctx, stop
	handler := NewHandler(o)

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: headerTimeout,
		// Requests end with the server, so open event and log streams do not hold up the shutdown.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}

	stopKeeping := keepCurrent(ctx, o.Core, look)

	// The kernel shuts the store down once the command returns, so what the pages started and the background work
	// end first.
	defer func() {
		stop()
		handler.Wait()
		stopKeeping()
	}()

	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "dashboard on http://127.0.0.1:%d (lo ui opens it)\n", o.Port)

	errs := make(chan error, 1)
	go func() { errs <- srv.Serve(ln) }()

	select {
	case err := <-errs:
		return fmt.Errorf("serve the dashboard: %w", err)
	case <-ctx.Done():
	}

	// lo ui must not find a server that is going away.
	_ = os.Remove(info)

	wait, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownWait)
	defer cancel()

	if err := srv.Shutdown(wait); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("stop the dashboard: %w", err)
	}

	return nil
}

// services are the handler's options the other modules provide: the core, the plugins and the MCP server.
func services(i do.Injector) (Options, error) {
	core, err := do.InvokeNamed[contract.Core](i, contract.CoreService)
	if err != nil {
		return Options{}, err
	}

	plugins, err := do.InvokeNamed[contract.Plugins](i, contract.PluginsService)
	if err != nil {
		return Options{}, err
	}

	mcp, err := do.InvokeNamed[contract.MCP](i, contract.MCPService)
	if err != nil {
		return Options{}, err
	}

	return Options{Core: core, Plugins: plugins, MCP: mcp}, nil
}

// keepCurrent starts what keeps the machine and its records current while the dashboard runs: the reads that record
// what stopped, the usage records, the look for a newer release, and the supervisor. The func it returns ends them, and
// returns once they have ended.
func keepCurrent(ctx context.Context, core contract.Core, look func(context.Context)) func() {
	ctx, cancel := context.WithCancel(ctx)

	var background sync.WaitGroup

	background.Go(func() { reconcile(ctx, core) })
	background.Go(func() { recordUsage(ctx, core) })
	background.Go(func() { look(ctx) })
	background.Go(func() { _ = core.Supervise(ctx) })

	return func() {
		cancel()
		background.Wait()
	}
}

// reconcile keeps state current while the dashboard runs: listing reconciles every workspace, which records the
// events of units that stopped on their own.
func reconcile(ctx context.Context, core contract.Core) {
	kernel.Every(ctx, reconcilePeriod, func() { _, _ = core.List(ctx) })
}

// recordUsage records what the running workspaces use while the dashboard runs, now and every
// [config.UsageRecordEvery].
func recordUsage(ctx context.Context, core contract.Core) {
	record := func() { _ = core.RecordUsage(ctx) }

	record()
	kernel.Every(ctx, config.UsageRecordEvery, record)
}

// open starts lo ui serve in the background unless it runs, waits until it answers, and opens the browser with a
// one-time sign-in code in the URL's fragment, which the page turns into its session.
func open(ctx context.Context, i do.Injector, flagPort int) (opened, error) {
	// The URL is on the browser's command line, which other users of the machine can read, so it carries a code that
	// signs in once and expires, not the install token.
	var code SignInCode

	url, err := adminCall(ctx, i, flagPort, http.MethodPost, "codes", &code)
	if err != nil {
		return opened{URL: url}, err
	}

	browser := "xdg-open"
	if runtime.GOOS == "darwin" {
		browser = "open"
	}

	page := url + "#code=" + code.Code
	if err = exec.CommandContext(ctx, browser, page).Run(); err != nil {
		return opened{URL: url}, contract.Errorf(contract.Unavailable, "%s %s: %w", browser, url, err)
	}

	return opened{URL: url}, nil
}

// ensureServer starts lo ui serve in the background unless it runs, and waits until it answers; it returns the
// server's loopback URL and the files it shares.
func ensureServer(ctx context.Context, i do.Injector, flagPort int) (string, paths, error) {
	home, err := config.EnsureHomeOf(i)
	if err != nil {
		return "", paths{}, err
	}

	files := filesOf(home)

	port, err := serverPort(ctx, files, flagPort)
	if err != nil {
		return "", files, err
	}

	if port == 0 {
		set, setErr := uiSettings(i, flagPort)
		if setErr != nil {
			return "", files, setErr
		}

		port = set.Port

		self, exeErr := os.Executable()
		if exeErr != nil {
			return "", files, fmt.Errorf("find lo: %w", exeErr)
		}

		if err = startServer(self, files, port); err != nil {
			return "", files, err
		}
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/", port)

	return url, files, waitHealthy(ctx, url+"api/health")
}

// serverPort is the port of the running server, or 0 when none runs. A server holds its lock a moment before it
// writes its address and a moment after it removed it, while it starts or stops; serverPort waits up to startWait
// for such a server to settle, since one that lo ui started then would only exit on the lock.
func serverPort(ctx context.Context, files paths, flagPort int) (int, error) {
	if err := os.MkdirAll(filepath.Dir(files.lock), dirMode); err != nil {
		return 0, fmt.Errorf("create %s: %w", filepath.Dir(files.lock), err)
	}

	deadline := time.Now().Add(startWait)

	for {
		info, held, err := readServer(files)
		port := info.Port

		if err != nil || port != 0 || !held {
			if err == nil && flagPort != 0 && port != 0 && flagPort != port {
				return 0, contract.Errorf(contract.Conflict, "lo ui serve already runs on port %d", port)
			}

			return port, err
		}

		if time.Now().After(deadline) {
			return 0, contract.Errorf(contract.Unavailable,
				"lo ui serve holds %s but wrote no address within %s; see ~/.localspace/logs/ui.log",
				files.lock, startWait)
		}

		select {
		case <-ctx.Done():
			return 0, fmt.Errorf("wait for the dashboard: %w", ctx.Err())
		case <-time.After(pollStart):
		}
	}
}

// readServer reports a server's ui.json, zero when it wrote none, and whether a server holds the lock.
func readServer(files paths) (running, bool, error) {
	lock := flock.New(files.lock)

	locked, err := lock.TryLock()
	if err != nil {
		return running{}, false, fmt.Errorf("check %s: %w", files.lock, err)
	}

	if locked {
		_ = lock.Unlock()

		return running{}, false, nil
	}

	var info running

	b, err := os.ReadFile(files.info)
	if err == nil {
		err = json.Unmarshal(b, &info)
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return running{}, true, fmt.Errorf("read %s: %w", files.info, err)
	}

	return info, true, nil
}

// startServer runs ui serve of the lo at exe detached, so it outlives this command, with its output in ui.log.
func startServer(exe string, files paths, port int, flags ...string) error {
	log, err := hostproc.OpenLog(files.log)
	if err != nil {
		return err
	}

	defer func() { _ = log.Close() }()

	// It outlives this command, so it must not be tied to its context.
	args := append([]string{"ui", "serve", "--port", strconv.Itoa(port)}, flags...)
	cmd := exec.Command(exe, args...) //nolint:noctx // see above
	cmd.Stdout, cmd.Stderr = log, log

	if err = procgroup.Start(cmd); err != nil {
		return fmt.Errorf("start lo ui serve: %w", err)
	}

	return cmd.Process.Release()
}

// waitHealthy polls url until it answers 200.
func waitHealthy(ctx context.Context, url string) error {
	deadline := time.Now().Add(startWait)

	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return fmt.Errorf("check the dashboard: %w", err)
		}

		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}

		if time.Now().After(deadline) {
			return contract.Errorf(
				contract.Unavailable,
				"lo ui serve did not answer within %s; see ~/.localspace/logs/ui.log",
				startWait,
			)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for the dashboard: %w", ctx.Err())
		case <-time.After(pollStart):
		}
	}
}
