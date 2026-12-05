package core_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// dependencies is a workspace shop-a that is up with the services of yaml on a [crashEngine], the directory its
// repository is checked out in, and a function that moves a clock the supervisor reads forward by d and makes it
// look once. The first look only remembers the files.
func dependencies(t *testing.T, services string) (*core.Core, *crashEngine, string, func(time.Duration)) {
	t.Helper()

	engine := &crashEngine{up: map[string]bool{}, starts: map[string]int{}}
	c := upOn(t, engine, services)

	ws, err := c.Get(t.Context(), "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	at := time.Now()
	tick := c.NewSupervisorClock(func() time.Time { return at })

	return c, engine, ws.Sources[0].Path, func(d time.Duration) {
		at = at.Add(d)

		tick(t.Context())
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lines is how many lines the file holds: how many times a command that appends to it ran.
func lines(t *testing.T, path string) int {
	t.Helper()

	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	return strings.Count(string(b), "\n")
}

func eventsOf(t *testing.T, c *core.Core, typ string) []string {
	t.Helper()

	events, err := c.Events(t.Context(), -1, 100)
	if err != nil {
		t.Fatal(err)
	}

	var out []string

	for _, ev := range events {
		if ev.Type == typ {
			out = append(out, ev.Unit+": "+ev.Message)
		}
	}

	return out
}

// Changes of a lockfile that come one after another, as a pull writes them, install once, when the files have
// stayed as they are for the quiet time, and start the service again.
func TestABurstOfLockfileChangesInstallsOnceAndRestarts(t *testing.T) {
	t.Parallel()

	count := filepath.Join(t.TempDir(), "installs")

	c, engine, dir, look := dependencies(t, fmt.Sprintf(
		`  web: {repo: booking-service, run: process, command: "true", install: "echo run >> %s", watch: [pnpm-lock.yaml]}`,
		count,
	))

	write(t, filepath.Join(dir, "pnpm-lock.yaml"), "a")
	look(0) // remembers the lockfile

	for _, text := range []string{"ab", "abc", "abcd"} {
		write(t, filepath.Join(dir, "pnpm-lock.yaml"), text)
		look(time.Second)
	}

	if lines(t, count) != 1 || engine.startsOf("web") != 1 {
		t.Fatalf("%d installs and %d starts inside the quiet time, want only the one of the first start",
			lines(t, count), engine.startsOf("web"))
	}

	look(2 * time.Second)
	look(2 * time.Second)

	if got := lines(t, count); got != 2 {
		t.Errorf("%d installs, want the first start's and one for the burst", got)
	}

	if got := engine.startsOf("web"); got != 2 {
		t.Errorf("web started %d times, want 2", got)
	}

	want := "web: pnpm-lock.yaml changed; reinstalled and restarted web"
	if got := eventsOf(t, c, contract.EventUnitRestarted); len(got) != 1 || got[0] != want {
		t.Errorf("events %q, want one: %q", got, want)
	}
}

// Two services in one directory with one install share it: it runs once for both, and each starts again.
func TestServicesOfOneEnvironmentShareOneInstall(t *testing.T) {
	t.Parallel()

	count := filepath.Join(t.TempDir(), "installs")
	install := fmt.Sprintf(`install: "echo run >> %s", watch: [uv.lock]`, count)

	_, engine, dir, look := dependencies(t, fmt.Sprintf(`
  api: {repo: booking-service, run: process, command: "true", %[1]s}
  worker: {repo: booking-service, run: process, command: "true", %[1]s}
  other: {repo: booking-service, run: process, command: "true", watch: false}
`, install))

	write(t, filepath.Join(dir, "uv.lock"), "a")
	look(0)
	write(t, filepath.Join(dir, "uv.lock"), "ab")
	look(time.Second)
	look(3 * time.Second)

	// Each of the two started once with the workspace, and the start before the change installed for each.
	if got := lines(t, count); got != 3 {
		t.Errorf("%d installs, want 2 for the start of the workspace and 1 for the change", got)
	}

	for name, want := range map[string]int{"api": 2, "worker": 2, "other": 1} {
		if got := engine.startsOf(name); got != want {
			t.Errorf("%s started %d times, want %d", name, got, want)
		}
	}
}

// A service whose install fails is not started onto the dependencies it left: it stops, fails with the end of the
// output and the command that tries again, and the user is told.
func TestAFailedInstallFailsTheServiceAndDoesNotRestartIt(t *testing.T) {
	t.Parallel()

	broken := filepath.Join(t.TempDir(), "broken")

	c, engine, dir, look := dependencies(t, fmt.Sprintf(
		`  web: {repo: booking-service, run: process, command: "true", watch: [go.sum], `+
			`install: "if [ -f %s ]; then echo 'ERR! no such package'; exit 1; fi"}`, broken))

	var (
		mu    sync.Mutex
		shown []string
	)

	c.SetNotifier(func(_ context.Context, text string) {
		mu.Lock()
		defer mu.Unlock()

		shown = append(shown, text)
	})

	write(t, filepath.Join(dir, "go.sum"), "a")
	look(0)
	write(t, broken, "")
	write(t, filepath.Join(dir, "go.sum"), "ab")
	look(time.Second)
	look(3 * time.Second)
	look(3 * time.Second)

	if got := serviceOf(t, c, "web"); got.Status != contract.UnitFailed || engine.startsOf("web") != 1 {
		t.Errorf("web is %s after %d starts, want failed after 1", got.Status, engine.startsOf("web"))
	}

	failed := eventsOf(t, c, contract.EventUnitFailed)
	if len(failed) != 1 || !strings.Contains(failed[0], "ERR! no such package") ||
		!strings.Contains(failed[0], "lo restart shop-a --service web") {
		t.Errorf("events %q, want one with the output and lo restart shop-a --service web", failed)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(shown) != 1 || !strings.Contains(shown[0], "lo restart shop-a --service web") {
		t.Errorf("notifications %q, want one with lo restart shop-a --service web", shown)
	}
}

// A change in the code of a package starts its consumers again and installs nothing, and one in its manifest installs
// for the consumers and starts them again; a service that does not use the package is left alone.
func TestAPackageSourceChangeRestartsConsumersAndAManifestChangeInstalls(t *testing.T) {
	t.Parallel()

	count := filepath.Join(t.TempDir(), "installs")
	install := fmt.Sprintf(`install: "echo run >> %s", watch: false`, count)

	c, engine, dir, look := dependencies(t, fmt.Sprintf(`
  api: {repo: booking-service, run: process, command: "true", %[1]s}
  worker: {repo: booking-service, run: process, command: "true", %[1]s}
  other: {repo: booking-service, run: process, command: "true", %[1]s}
packages:
  shared-lib: {repo: booking-service, path: python/shared, consumers: [api, worker]}
`, install))

	lib := filepath.Join(dir, "python", "shared")
	write(t, filepath.Join(lib, "mod.py"), "a")
	write(t, filepath.Join(lib, "pyproject.toml"), "a")
	look(0)

	start := lines(t, count)

	write(t, filepath.Join(lib, "mod.py"), "ab")
	look(time.Second)
	look(3 * time.Second)

	if lines(t, count) != start {
		t.Errorf("a source change installed: %d installs, want %d", lines(t, count), start)
	}

	for name, want := range map[string]int{"api": 2, "worker": 2, "other": 1} {
		if got := engine.startsOf(name); got != want {
			t.Errorf("after the source change %s started %d times, want %d", name, got, want)
		}
	}

	write(t, filepath.Join(lib, "pyproject.toml"), "ab")
	look(time.Second)
	look(3 * time.Second)

	if got := lines(t, count); got != start+1 {
		t.Errorf("%d installs after the manifest change, want 1 more than the %d before: one environment", got, start)
	}

	for name, want := range map[string]int{"api": 3, "worker": 3, "other": 1} {
		if got := engine.startsOf(name); got != want {
			t.Errorf("after the manifest change %s started %d times, want %d", name, got, want)
		}
	}

	got := eventsOf(t, c, contract.EventUnitRestarted)
	if len(got) != 4 || got[0] != "api: shared-lib source changed; restarted api" ||
		got[2] != "api: shared-lib pyproject.toml changed; reinstalled and restarted api" {
		t.Errorf("events %q", got)
	}
}

// A consumer whose venv holds an installed copy of a package, or an editable install of other code, does not run
// the workspace's code of it: up warns, with the way to fix it, and says nothing for an editable install of the
// workspace's checkout.
func TestUpWarnsWhenAConsumerDoesNotUseTheWorkspacesPackage(t *testing.T) {
	t.Parallel()

	engine := &crashEngine{up: map[string]bool{}, starts: map[string]int{}}
	c := upOn(t, engine, `
  api: {repo: booking-service, run: process, command: "true"}
  worker: {repo: booking-service, run: process, command: "true", dir: worker}
packages:
  shared-lib: {repo: booking-service, path: shared, consumers: [api, worker]}
`)

	ws, err := c.Get(t.Context(), "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	dir := ws.Sources[0].Path
	write(t, filepath.Join(dir, "shared", "pyproject.toml"), "[project]\nname = \"shared-lib\"\n")

	site := func(venv string) string {
		return filepath.Join(venv, "lib", "python3.12", "site-packages", "shared_lib-1.0.dist-info")
	}

	// api has a copy from an index; worker an editable install of the workspace's code.
	write(t, filepath.Join(site(filepath.Join(dir, ".venv")), "METADATA"), "")
	write(t, filepath.Join(site(filepath.Join(dir, "worker", ".venv")), "direct_url.json"),
		fmt.Sprintf(`{"url": "file://%s", "dir_info": {"editable": true}}`, filepath.Join(dir, "shared")))

	res, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"})
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Warnings) != 1 ||
		!strings.Contains(res.Warnings[0], "api uses package shared-lib: its venv holds an installed copy") ||
		!strings.Contains(res.Warnings[0], "pip install -e "+filepath.Join(dir, "shared")) {
		t.Errorf("warnings %q, want one for api with the install -e fix", res.Warnings)
	}
}
