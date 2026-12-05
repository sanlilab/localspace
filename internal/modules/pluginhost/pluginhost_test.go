//go:build unix

package pluginhost_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/modules/pluginhost"
	"github.com/sanlilab/localspace/internal/release"
	"github.com/sanlilab/localspace/sdk"
)

// The plugin protocol carries contract types as JSON through the sdk's mirror types; a field renamed or missing on
// one side would silently drop data at the plugin boundary.
func TestSDKTypesCarryContractJSONUnchanged(t *testing.T) {
	t.Parallel()

	u := contract.Unit{
		Owner: "ws", Name: "web", Group: "ls-ws", Endpoint: "orbstack", Dir: "/src", Network: "ls-ws", Image: "img",
		Command: "run", Args: []string{"a"}, Entrypoint: []string{"/e"}, Env: map[string]string{"K": "V"}, Port: 1,
		HostPort: 2, BindHost: "192.168.1.2", Publish: []int{3}, PublishUDP: []int{4}, HostNames: []string{"a.b.lo"},
		Ports:    []contract.PortMap{{Host: 5, Container: 6}},
		Mounts:   []contract.Mount{{Source: "v", Target: "/t", Bind: true, ReadOnly: true, External: true}},
		Networks: []string{"n"}, HostNetwork: true, NoCache: true, LogFile: "/l", Platform: "linux/amd64",
		WorkingDir: "/w", CapAdd: []string{"NET_ADMIN"},
	}

	want, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}

	var mirror sdk.Unit
	if err = json.Unmarshal(want, &mirror); err != nil {
		t.Fatal(err)
	}

	got, err := json.Marshal(mirror)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, want) {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// buildPlugin builds the plugin pkg of the module in moduleDir as dir/name.
func buildPlugin(t *testing.T, dir, name, moduleDir, pkg string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(dir, name), pkg)
	cmd.Dir = moduleDir

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build plugin %s: %v\n%s", pkg, err, out)
	}
}

func buildExample(t *testing.T, dir, name string) {
	t.Helper()
	buildPlugin(t, dir, name, filepath.Join("..", "..", "..", "sdk"), "./examples/envsecret")
}

// A plugin must reach lo as a provider the core invokes by name and as a command; two plugins claiming the same
// provider must stop lo from starting rather than one silently winning.
func TestPluginsProvideServicesAndCommandsAndMayNotCollide(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	buildExample(t, dir, "lo-plugin-envsecret")

	var out bytes.Buffer

	k, err := kernel.New(kernel.Options{Stdout: &out, Stderr: &out}, pluginhost.Module{Dir: dir, Env: []string{
		"LOCALSPACE_SECRET_STRAPI_APP_KEYS=k1",
	}}, probe{})
	if err != nil {
		t.Fatal(err)
	}

	if code := k.Run(t.Context(), []string{"probe"}); code != 0 || !strings.Contains(out.String(), "k1") {
		t.Fatalf("secret through secret.env: exit %d, %q", code, out.String())
	}

	out.Reset()

	if code := k.Run(t.Context(), []string{"hello"}); code != 0 || out.String() != "hello from envsecret\n" {
		t.Fatalf("lo hello: exit %d, %q", code, out.String())
	}

	if err = os.Link(
		filepath.Join(dir, "lo-plugin-envsecret"),
		filepath.Join(dir, "lo-plugin-envsecret2"),
	); err != nil {
		t.Fatal(err)
	}

	_, err = kernel.New(kernel.Options{}, pluginhost.Module{Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "secret.env") {
		t.Fatalf("two plugins providing secret.env: got %v", err)
	}
}

// An MCP tool takes an arguments object, and the MCP server panics on any other input schema: a plugin declaring
// one must be refused before `lo mcp` could start with it.
func TestPluginToolMustTakeAnObject(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	buildPlugin(t, dir, "lo-plugin-testengine", ".", "./testdata/testengine")

	_, err := kernel.New(kernel.Options{}, pluginhost.Module{
		Dir: dir, Env: []string{`TESTENGINE_TOOL_SCHEMA={"type":"string"}`},
	})
	if err == nil || !strings.Contains(err.Error(), "input schema") {
		t.Fatalf("a tool taking a string: got %v", err)
	}
}

// probe resolves a secret through the plugin's provider, as the core does.
type probe struct{}

func (probe) Name() string { return "probe" }

func (probe) Register(r *kernel.Registrar) error {
	r.Command(&cobra.Command{Use: "probe", RunE: func(cmd *cobra.Command, _ []string) error {
		s, err := do.InvokeNamed[contract.Secret](r.Injector(), "secret.env")
		if err != nil {
			return err
		}

		v, err := s.Resolve(cmd.Context(), "strapi/app_keys")
		if err != nil {
			return err
		}

		_, err = cmd.OutOrStdout().Write([]byte(v))

		return err
	}})

	return nil
}

// An engine plugin's exec must carry stdin and keep stdout, stderr and the exit code apart, and must return when the
// command ignores a stdin that never ends, as a terminal's does not. A cancelled call must reach the plugin and end
// what the command started. Its stats must reach the core as a Stater's: the usage sample drops units that fail to
// measure without saying so.
func TestPluginEngineExecsAndMeasures(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	buildPlugin(t, dir, "lo-plugin-testengine", ".", "./testdata/testengine")

	run := func(ctx context.Context, e contract.Engine) {
		var stdout, stderr bytes.Buffer

		code, err := e.Exec(ctx, contract.Unit{}, nil, []string{"sh", "-c", "cat; echo oops >&2; exit 3"},
			contract.Stdio{In: strings.NewReader("in"), Out: &stdout, Err: &stderr})
		if err != nil || code != 3 || stdout.String() != "in" || stderr.String() != "oops\n" {
			t.Errorf("exec: code %d, err %v, stdout %q, stderr %q", code, err, stdout.String(), stderr.String())
		}

		never, _ := io.Pipe()

		waitCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()

		if code, err = e.Exec(waitCtx, contract.Unit{}, nil, []string{"true"}, contract.Stdio{In: never}); err != nil {
			t.Errorf("exec with an endless stdin: code %d, err %v", code, err)
		}

		cancelledExecEnds(ctx, t, e)

		stater, ok := e.(contract.Stater)
		if !ok {
			t.Fatal("a plugin's engine is no contract.Stater")
		}

		stats, err := stater.Stats(ctx, "", []contract.Handle{{"pid": "1"}})
		if want := (contract.Stats{CPU: 12.5, Memory: 1 << 20}); err != nil || stats[0] != want {
			t.Errorf("stats: %v, %v; want %v", stats, err, want)
		}
	}

	var out bytes.Buffer

	k, err := kernel.New(kernel.Options{Stdout: &out, Stderr: &out}, pluginhost.Module{Dir: dir}, engineProbe{run: run})
	if err != nil {
		t.Fatal(err)
	}

	if code := k.Run(t.Context(), []string{"engineprobe"}); code != 0 {
		t.Fatalf("engineprobe: exit %d, %s", code, out.String())
	}
}

// cancelledExecEnds cancels an exec whose command started a child and checks that both are gone.
func cancelledExecEnds(ctx context.Context, t *testing.T, e contract.Engine) {
	t.Helper()

	pidFile := filepath.Join(t.TempDir(), "pid")
	execCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)

	go func() {
		_, err := e.Exec(
			execCtx,
			contract.Unit{},
			nil,
			[]string{"sh", "-c", "echo $$ > " + pidFile + "; sleep 60 & sleep 60"},
			contract.Stdio{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard},
		)
		done <- err
	}()

	var pid int
	for deadline := time.Now().Add(10 * time.Second); pid == 0 && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
		b, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}

	cancel()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("a cancelled exec through the plugin did not return")
	}

	if pid == 0 {
		t.Fatal("the command did not start")
	}

	// The killed background sleep is reparented to init, which reaps it a moment later (Linux).
	alive := func() bool { return !errors.Is(syscall.Kill(-pid, 0), syscall.ESRCH) }
	for deadline := time.Now().Add(5 * time.Second); alive() && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
	}

	if alive() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)

		t.Error("a cancelled exec through the plugin left the command's processes running")
	}
}

// engineProbe runs a check against the plugin's engine.test, as the core invokes an engine.
type engineProbe struct {
	run func(context.Context, contract.Engine)
}

func (engineProbe) Name() string { return "engineprobe" }

func (p engineProbe) Register(r *kernel.Registrar) error {
	r.Command(&cobra.Command{Use: "engineprobe", RunE: func(cmd *cobra.Command, _ []string) error {
		e, err := do.InvokeNamed[contract.Engine](r.Injector(), "engine.test")
		if err != nil {
			return err
		}

		p.run(cmd.Context(), e)

		return nil
	}})

	return nil
}

// A named plugin comes from the GitHub release of lo's version and is refused unless the release's checksums vouch
// for it; a plugin whose provider another one has would keep lo from starting, so it is refused before it lands.
func TestPluginInstallChecksAndRefusesCollisions(t *testing.T) {
	t.Parallel()

	assets := t.TempDir()
	asset := release.PluginAsset("envsecret", runtime.GOOS, runtime.GOARCH)
	buildExample(t, assets, asset)

	binary, err := os.ReadFile(filepath.Join(assets, asset))
	if err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(binary)

	var checksum atomic.Value
	checksum.Store(strings.Repeat("0", 64))

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	mux.HandleFunc("GET /releases/tags/v1.2.3", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"assets": [{"name": %q, "url": %q}, {"name": "checksums.txt", "url": %q}]}`,
			asset, srv.URL+"/assets/1", srv.URL+"/assets/2")
	})
	mux.HandleFunc("GET /assets/1", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(binary) })
	mux.HandleFunc("GET /assets/2", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "%s  %s\n", checksum.Load(), asset)
	})

	plugins := filepath.Join(t.TempDir(), "plugins") // not there yet, as on a new machine

	lo := func(args ...string) (int, string) {
		var out bytes.Buffer

		k, newErr := kernel.New(kernel.Options{Version: "v1.2.3", Stdout: &out, Stderr: &out},
			pluginhost.Module{Dir: plugins, Releases: srv.URL})
		if newErr != nil {
			t.Fatal(newErr)
		}

		return k.Run(t.Context(), args), out.String()
	}

	if code, out := lo("plugin", "install", "envsecret"); code == 0 {
		t.Fatalf("a binary the checksums do not vouch for was installed: %s", out)
	}

	if _, statErr := os.Stat(filepath.Join(plugins, "lo-plugin-envsecret")); !os.IsNotExist(statErr) {
		t.Fatalf("a refused plugin is in the plugins directory: %v", statErr)
	}

	checksum.Store(hex.EncodeToString(sum[:]))

	if code, out := lo("plugin", "install", "envsecret"); code != 0 {
		t.Fatalf("install: exit %d, %s", code, out)
	}

	if code, out := lo("hello"); code != 0 || out != "hello from envsecret\n" {
		t.Fatalf("the installed plugin's command: exit %d, %q", code, out)
	}

	if code, out := lo("plugin", "install", "envsecret"); code != 0 {
		t.Fatalf("installing a plugin again, over its own command: exit %d, %s", code, out)
	}

	if code, out := lo("plugin", "install", filepath.Join(assets, asset), "--name", "other"); code == 0 ||
		!strings.Contains(out, "secret.env") {
		t.Fatalf("a second provider of secret.env: exit %d, %s", code, out)
	}

	// A module of lo has the command hello: a plugin adding it too would keep lo from starting.
	fresh := filepath.Join(t.TempDir(), "plugins")
	modules := func() []kernel.Module {
		return []kernel.Module{helloModule{}, pluginhost.Module{Dir: fresh, Releases: srv.URL}}
	}

	var out bytes.Buffer

	k, err := kernel.New(kernel.Options{Stdout: &out, Stderr: &out}, modules()...)
	if err != nil {
		t.Fatal(err)
	}

	if code := k.Run(t.Context(), []string{"plugin", "install", filepath.Join(assets, asset)}); code == 0 ||
		!strings.Contains(out.String(), `"hello"`) {
		t.Fatalf("a plugin adding lo's command hello: exit %d, %s", code, out.String())
	}

	if _, err = kernel.New(kernel.Options{}, modules()...); err != nil {
		t.Fatalf("lo no longer starts: %v", err)
	}
}

// helloModule adds the command hello, which the envsecret example plugin adds too.
type helloModule struct{}

func (helloModule) Name() string { return "hello" }

func (helloModule) Register(r *kernel.Registrar) error {
	r.Command(&cobra.Command{Use: "hello", RunE: func(*cobra.Command, []string) error { return nil }})

	return nil
}

// `lo ui serve` is one long command: a plugin installed from the dashboard, or by `lo plugin install` beside it,
// must be usable by that running lo, not only after a restart, and one removed must stop being used at once rather
// than run a binary that is gone.
func TestAPluginInstalledWhileLoRunsIsUsableAtOnce(t *testing.T) {
	t.Parallel()

	built := t.TempDir()
	buildExample(t, built, "lo-plugin-envsecret")

	binary := filepath.Join(built, "lo-plugin-envsecret")
	env := []string{"LOCALSPACE_SECRET_STRAPI_APP_KEYS=k1"}
	install := func(ctx context.Context, p contract.Plugins, _ string) error {
		_, err := p.Install(ctx, contract.PluginInstall{Source: binary})

		return err
	}

	for _, tc := range []struct {
		name    string
		install func(ctx context.Context, plugins contract.Plugins, dir string) error
		want    string
	}{
		{"installed through this lo, as the dashboard does", install, "k1"},
		{"installed by another lo process, then listed", func(ctx context.Context, p contract.Plugins, dir string) error {
			if err := os.Link(binary, filepath.Join(dir, "lo-plugin-envsecret")); err != nil {
				return err
			}

			_, err := p.List(ctx)

			return err
		}, "k1"},
		{"installed, then removed", func(ctx context.Context, p contract.Plugins, dir string) error {
			if err := install(ctx, p, dir); err != nil {
				return err
			}

			_, err := p.Remove(ctx, "envsecret")

			return err
		}, "could not find service `secret.env`"},
	} {
		dir := t.TempDir()

		var out bytes.Buffer

		k, err := kernel.New(kernel.Options{Stdout: &out, Stderr: &out},
			pluginhost.Module{Dir: dir, Env: env}, liveProbe{dir: dir, install: tc.install})
		if err != nil {
			t.Fatal(err)
		}

		if code := k.Run(t.Context(), []string{"live"}); !strings.Contains(out.String(), tc.want) ||
			(code == 0) != (tc.want == "k1") {
			t.Errorf("%s: exit %d, %q; want %q", tc.name, code, out.String(), tc.want)
		}
	}
}

// liveProbe installs a plugin and then uses it within one command, as `lo ui serve` does.
type liveProbe struct {
	dir     string
	install func(ctx context.Context, plugins contract.Plugins, dir string) error
}

func (liveProbe) Name() string { return "live" }

func (l liveProbe) Register(r *kernel.Registrar) error {
	r.Command(&cobra.Command{Use: "live", RunE: func(cmd *cobra.Command, _ []string) error {
		plugins, err := do.InvokeNamed[contract.Plugins](r.Injector(), contract.PluginsService)
		if err != nil {
			return err
		}

		if err = l.install(cmd.Context(), plugins, l.dir); err != nil {
			return err
		}

		s, err := do.InvokeNamed[contract.Secret](r.Injector(), "secret.env")
		if err != nil {
			return err
		}

		v, err := s.Resolve(cmd.Context(), "strapi/app_keys")
		if err != nil {
			return err
		}

		_, err = cmd.OutOrStdout().Write([]byte(v))

		return err
	}})

	return nil
}

// A workspace keeps the engine and resource providers it was created with: removing the plugin under it would
// leave it unable to start or stop, so removal is refused, naming it, and the list says what uses each plugin.
func TestAPluginInUseIsNotRemoved(t *testing.T) {
	t.Parallel()

	built, dir := t.TempDir(), t.TempDir()
	buildExample(t, built, "lo-plugin-envsecret")

	if err := os.Link(
		filepath.Join(built, "lo-plugin-envsecret"),
		filepath.Join(dir, "lo-plugin-envsecret"),
	); err != nil {
		t.Fatal(err)
	}

	// One kernel per command, as each lo command is its own process.
	lo := func(args ...string) (int, []byte) {
		var out bytes.Buffer

		k, err := kernel.New(kernel.Options{Stdout: &out, Stderr: &out},
			usersModule{"secret.env": {"shop-a"}}, pluginhost.Module{Dir: dir})
		if err != nil {
			t.Fatal(err)
		}

		return k.Run(t.Context(), args), out.Bytes()
	}

	var listed []contract.Plugin
	if code, out := lo("plugin", "ls", "--json"); code != 0 || json.Unmarshal(out, &listed) != nil ||
		len(listed) != 1 || !slices.Equal(listed[0].UsedBy, []string{"shop-a"}) {
		t.Fatalf("plugin ls: exit %d, %s", code, out)
	}

	if code, out := lo("plugin", "rm", "envsecret"); code == 0 || !bytes.Contains(out, []byte("shop-a")) {
		t.Fatalf("plugin rm of a plugin in use: exit %d, %s", code, out)
	}

	if _, err := os.Stat(filepath.Join(dir, "lo-plugin-envsecret")); err != nil {
		t.Fatalf("the plugin in use is gone: %v", err)
	}
}

// usersModule stands in for the core's record of what uses each provider.
type usersModule map[string][]string

func (usersModule) Name() string { return "users" }

func (u usersModule) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.ProviderUsers](r.Injector(), contract.UsersService, u)

	return nil
}

func (u usersModule) ProviderUsers(context.Context) (map[string][]string, error) { return u, nil }
