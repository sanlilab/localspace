package pluginhost_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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

func buildExample(t *testing.T, dir, name string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(dir, name), "./examples/envsecret")
	cmd.Dir = filepath.Join("..", "..", "..", "sdk")

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build the example plugin: %v\n%s", err, out)
	}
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
