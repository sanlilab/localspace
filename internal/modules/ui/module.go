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
	"syscall"
	"time"

	"github.com/gofrs/flock"
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the module's name.
const ServiceName = "ui"

const (
	tokenBytes      = 32
	fileMode        = 0o600
	dirMode         = 0o700
	reconcilePeriod = 5 * time.Second
	// recordPeriod is how often what the running workspaces use is recorded for their templates' averages.
	recordPeriod  = 5 * time.Minute
	shutdownWait  = 5 * time.Second
	startWait     = 10 * time.Second
	headerTimeout = 10 * time.Second
	pollStart     = 100 * time.Millisecond
)

// Module plugs the dashboard into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register adds `lo ui` and `lo ui serve`.
func (Module) Register(r *kernel.Registrar) error {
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
	var port int

	cmd := &cobra.Command{
		Use:   "ui",
		Short: "Open the web dashboard, starting lo ui serve when it is not running",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) (opened, error) { return open(cmd.Context(), port) },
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
		RunE:  func(cmd *cobra.Command, _ []string) error { return serve(cmd, i, port) },
	}

	cmd.PersistentFlags().IntVar(&port, "port", 0, "port on 127.0.0.1; default ui.port of config.yaml, 7090")
	cmd.AddCommand(serve)

	return cmd
}

// paths are the files the server and lo ui share.
type paths struct {
	lock, info, token, log string
}

func filesOf(home string) paths {
	return paths{
		lock:  filepath.Join(home, "locks", "ui.lock"),
		info:  filepath.Join(home, "ui.json"),
		token: filepath.Join(home, "ui.token"),
		log:   filepath.Join(home, "logs", "ui.log"),
	}
}

func portOf(flagPort int) (int, error) {
	if flagPort != 0 {
		return flagPort, nil
	}

	settings, err := config.Load()
	if err != nil {
		return 0, err
	}

	return settings.UI.Port, nil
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
	port, err := portOf(flagPort)
	if err != nil {
		return err
	}

	home, err := config.EnsureHome()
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

	o.Port, o.Token, o.Dist = port, token, dashboardDist()

	var lc net.ListenConfig

	ln, err := lc.Listen(cmd.Context(), "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return contract.Errorf(contract.Unavailable, "listen on 127.0.0.1:%d: %w", port, err)
	}

	info, err := json.Marshal(running{Port: port, PID: os.Getpid()})
	if err != nil {
		return fmt.Errorf("encode %s: %w", files.info, err)
	}

	if err = os.WriteFile(files.info, info, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", files.info, err)
	}

	defer func() { _ = os.Remove(files.info) }()

	srv := &http.Server{
		Handler:           NewHandler(o),
		ReadHeaderTimeout: headerTimeout,
		// Requests end with the command, so open event and log streams do not hold up the shutdown; state changes
		// run detached from their request and finish.
		BaseContext: func(net.Listener) context.Context { return cmd.Context() },
	}

	go reconcile(cmd.Context(), o.Core)
	go recordUsage(cmd.Context(), o.Core)

	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "dashboard on http://127.0.0.1:%d (lo ui opens it)\n", port)

	errs := make(chan error, 1)
	go func() { errs <- srv.Serve(ln) }()

	select {
	case err = <-errs:
		return fmt.Errorf("serve the dashboard: %w", err)
	case <-cmd.Context().Done():
	}

	// lo ui must not find a server that is going away.
	_ = os.Remove(files.info)

	ctx, cancel := context.WithTimeout(context.WithoutCancel(cmd.Context()), shutdownWait)
	defer cancel()

	if err = srv.Shutdown(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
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

// reconcile keeps state current while the dashboard runs: listing reconciles every workspace, which records the
// events of units that stopped on their own.
func reconcile(ctx context.Context, core contract.Core) {
	tick := time.NewTicker(reconcilePeriod)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			_, _ = core.List(ctx)
		}
	}
}

// recordUsage records what the running workspaces use while the dashboard runs, now and every recordPeriod.
func recordUsage(ctx context.Context, core contract.Core) {
	tick := time.NewTicker(recordPeriod)
	defer tick.Stop()

	for {
		_ = core.RecordUsage(ctx)

		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// open starts lo ui serve in the background unless it runs, waits until it answers, and opens the browser with the
// token in the URL's fragment, which the page turns into its session.
func open(ctx context.Context, flagPort int) (opened, error) {
	home, err := config.EnsureHome()
	if err != nil {
		return opened{}, err
	}

	files := filesOf(home)

	port, err := serverPort(files, flagPort)
	if err != nil {
		return opened{}, err
	}

	if port == 0 {
		if port, err = portOf(flagPort); err != nil {
			return opened{}, err
		}

		if err = startServer(files, port); err != nil {
			return opened{}, err
		}
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	if err = waitHealthy(ctx, url+"api/health"); err != nil {
		return opened{URL: url}, err
	}

	token, err := os.ReadFile(files.token)
	if err != nil {
		return opened{URL: url}, fmt.Errorf("read %s: %w", files.token, err)
	}

	browser := "xdg-open"
	if runtime.GOOS == "darwin" {
		browser = "open"
	}

	page := url + "#token=" + strings.TrimSpace(string(token))
	if err = exec.CommandContext(ctx, browser, page).Run(); err != nil {
		return opened{URL: url}, contract.Errorf(contract.Unavailable, "%s %s: %w", browser, url, err)
	}

	return opened{URL: url}, nil
}

// serverPort is the port of the running server, or 0 when none runs.
func serverPort(files paths, flagPort int) (int, error) {
	if err := os.MkdirAll(filepath.Dir(files.lock), dirMode); err != nil {
		return 0, fmt.Errorf("create %s: %w", filepath.Dir(files.lock), err)
	}

	lock := flock.New(files.lock)

	locked, err := lock.TryLock()
	if err != nil {
		return 0, fmt.Errorf("check %s: %w", files.lock, err)
	}

	if locked {
		_ = lock.Unlock()

		return 0, nil
	}

	var info running

	b, err := os.ReadFile(files.info)
	if err == nil {
		err = json.Unmarshal(b, &info)
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("read %s: %w", files.info, err)
	}

	if flagPort != 0 && info.Port != 0 && flagPort != info.Port {
		return 0, contract.Errorf(contract.Conflict, "lo ui serve already runs on port %d", info.Port)
	}

	return info.Port, nil
}

// startServer runs lo ui serve detached, so it outlives this command, with its output in ui.log.
func startServer(files paths, port int) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find lo: %w", err)
	}

	if err = os.MkdirAll(filepath.Dir(files.log), dirMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(files.log), err)
	}

	log, err := os.OpenFile(files.log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, fileMode)
	if err != nil {
		return fmt.Errorf("open %s: %w", files.log, err)
	}

	defer func() { _ = log.Close() }()

	// It outlives this command, so it must not be tied to its context.
	cmd := exec.Command(self, "ui", "serve", "--port", strconv.Itoa(port)) //nolint:noctx // see above
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err = cmd.Start(); err != nil {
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
