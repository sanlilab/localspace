package pluginhost_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/modules/pluginhost"
	"github.com/sanlilab/localspace/sdk"
)

// The plugin protocol carries contract types as JSON through the sdk's mirror types; a field renamed or missing on
// one side would silently drop data at the plugin boundary.
func TestSDKTypesCarryContractJSONUnchanged(t *testing.T) {
	t.Parallel()

	u := contract.Unit{
		Owner: "ws", Name: "web", Endpoint: "orbstack", Dir: "/src", Network: "ls-ws", Image: "img", Command: "run",
		Args: []string{"a"}, Env: map[string]string{"K": "V"}, Port: 1, HostPort: 2, BindHost: "192.168.1.2",
		Publish: []int{3}, PublishUDP: []int{4}, HostNames: []string{"a.b.lo"},
		Mounts:   []contract.Mount{{Source: "v", Target: "/t", Bind: true, ReadOnly: true}},
		Networks: []string{"n"}, HostNetwork: true, NoCache: true, LogFile: "/l",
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
// command ignores a stdin that never ends, as a terminal's does not. Its stats must reach the core as a Stater's: the
// usage sample drops units that fail to measure without saying so.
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
