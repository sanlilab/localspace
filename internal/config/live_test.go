package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/gofrs/flock"

	"github.com/sanlilab/localspace/internal/config"
)

// saveWaits is long enough for a save to reach the lock that it waits for.
const saveWaits = 200 * time.Millisecond

func open(t *testing.T, file string) *config.Live {
	t.Helper()

	live, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}

	return live
}

func write(t *testing.T, file, content string) {
	t.Helper()

	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A lo that runs for days reads config.yaml as it is now: an edit by hand shows at the next read, of any setting,
// also when it leaves the file as long as it was. A file that says nothing keeps the settings in force: one that does
// not load, as one saved halfway through an edit, and one that is gone or empty, as it is for a moment while an
// editor saves it. A file with only a comment left says that nothing is set, which gives the defaults.
func TestLiveFollowsTheFile(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "config.yaml")
	write(t, file, "ports: 21000-21999\n")

	live := open(t, file)
	says := func(content string) func() { return func() { write(t, file, content) } }
	gone := func() {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}

	for _, step := range []struct {
		name    string
		change  func()
		ports   string
		records bool
	}{
		{"an edit of one setting", says("ports: 30000-30999\n"), "30000-30999", true},
		{"an edit of another", says("ports: 30000-30999\nusage:\n  record: false\n"), "30000-30999", false},
		{"a file that does not load", says("ports: [\n"), "30000-30999", false},
		{"the file fixed", says("ports: 40000-40999\nusage: {record: true}\n"), "40000-40999", true},
		{"the file gone", gone, "40000-40999", true},
		{"a file where none was", says("ports: 50000-50999\nusage: {record: false}\n"), "50000-50999", false},
		{"the file empty", says(""), "50000-50999", false},
		{"only a comment left", says("# nothing set\n"), "", true},
	} {
		step.change()

		if got := live.Get(); got.Ports != step.ports || got.Usage.Records() != step.records {
			t.Errorf("%s: ports %q and usage recorded %v, want %q and %v",
				step.name, got.Ports, got.Usage.Records(), step.ports, step.records)
		}
	}
}

// A file that lo cannot read keeps the settings in force, and lo reads it once it can, though nothing else about the
// file changed: a file that another program held for a moment is not left unread.
func TestLiveReadsAFileOnceItCanBeRead(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("this user reads a file whatever its mode says")
	}

	file := filepath.Join(t.TempDir(), "config.yaml")
	write(t, file, "ports: 21000-21999\n")

	live := open(t, file)

	write(t, file, "ports: 30000-30999\n")

	for _, step := range []struct {
		name  string
		mode  os.FileMode
		ports string
	}{
		{"while the file cannot be read", 0, "21000-21999"},
		{"once it can", 0o600, "30000-30999"},
	} {
		if err := os.Chmod(file, step.mode); err != nil {
			t.Fatal(err)
		}

		if got := live.Get().Ports; got != step.ports {
			t.Errorf("%s: ports %q, want %q", step.name, got, step.ports)
		}
	}
}

// What one lo saves, another that runs reads at once, also when the file is as long as before: lo ui serve and
// lo mcp so hold the same settings as the command that changed them.
func TestLiveReadsWhatAnotherLoSaved(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "config.yaml")
	running, other := open(t, file), open(t, file)

	for _, port := range []int{8081, 8082, 8083} {
		proxy := config.ProxySettings{HTTPPort: port}.WithDefaults()
		if err := other.SaveProxy(proxy); err != nil {
			t.Fatal(err)
		}

		if got := running.Get().Proxy.HTTPPort; got != port {
			t.Errorf("the proxy's HTTP port is %d, want the %d that the other lo saved", got, port)
		}
	}
}

// A save waits for another lo that saves at that moment. A read of the settings does not wait with it: the dashboard
// and the supervisor keep working while a save is held up.
func TestAReadOfTheSettingsDoesNotWaitForASave(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "config.yaml")
	write(t, file, "ports: 21000-21999\n")

	live := open(t, file)

	// Another lo holds the file for a save of its own.
	other := flock.New(file + ".lock")
	if err := other.Lock(); err != nil {
		t.Fatal(err)
	}

	saved := make(chan error, 1)

	go func() {
		off := false
		saved <- live.SaveUsage(config.UsageSettings{Record: &off})
	}()

	select {
	case err := <-saved:
		t.Fatalf("the save did not wait for the other lo: %v", err)
	case <-time.After(saveWaits):
	}

	read := make(chan string, 1)

	go func() { read <- live.Get().Ports }()

	select {
	case got := <-read:
		if got != "21000-21999" {
			t.Errorf("ports %q while the save waits, want 21000-21999", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("a read of the settings waits for the save")
	}

	if err := other.Unlock(); err != nil {
		t.Fatal(err)
	}

	if err := <-saved; err != nil {
		t.Fatal(err)
	}

	if live.Get().Usage.Records() {
		t.Error("usage is still recorded after the save went through")
	}
}

// A save holds for the lo that made it even while the file as a whole does not load: the settings page then still
// shows what it saved, and the rest stays as it was in force.
func TestASaveHoldsWhileTheFileDoesNotLoad(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "config.yaml")
	write(t, file, "ports: 21000-21999\n")

	live := open(t, file)

	// The file reads as YAML, so a save goes through, and lo refuses it for the key that is no setting.
	write(t, file, "ports: 30000-30999\nno_setting: 1\n")

	off := false
	if err := live.SaveUsage(config.UsageSettings{Record: &off}); err != nil {
		t.Fatal(err)
	}

	if got := live.Get(); got.Usage.Records() || got.Ports != "21000-21999" {
		t.Errorf("usage recorded %v and ports %q, want the saved false and the ports in force, 21000-21999",
			got.Usage.Records(), got.Ports)
	}
}

// Settings that no file backs change with a save, which has no file to write.
func TestFixedSettingsChangeWithASave(t *testing.T) {
	t.Parallel()

	live := config.Fixed(config.Settings{Ports: "21000-21999"})

	if err := live.SaveContextPattern("[A-Z]+-[0-9]+"); err != nil {
		t.Fatal(err)
	}

	if got := live.Get(); got.ContextPattern != "[A-Z]+-[0-9]+" || got.Ports != "21000-21999" || live.File() != "" {
		t.Errorf("after the save: pattern %q, ports %q, file %q", got.ContextPattern, got.Ports, live.File())
	}
}

// The dirs of the settings in force are the directories themselves, with a file and without one. The file keeps ~/
// as the user wrote it, so that it reads the same on another machine.
func TestSaveDirsKeepsTheHomeShorthandInTheFile(t *testing.T) {
	t.Parallel()

	user, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory:", err)
	}

	file := filepath.Join(t.TempDir(), "config.yaml")

	for name, live := range map[string]*config.Live{"with a file": open(t, file), "fixed": config.Fixed(config.Settings{})} {
		if err = live.SaveDirs(config.DirSettings{Repos: "~/code"}); err != nil {
			t.Fatal(err)
		}

		if got, want := live.Get().Dirs.Repos, filepath.Join(user, "code"); got != want {
			t.Errorf("%s: the repos directory in force is %q, want %q", name, got, want)
		}

		if err = live.SaveDirs(config.DirSettings{Repos: "relative"}); err == nil {
			t.Errorf("%s: a directory that is not absolute was saved", name)
		}
	}

	text, err := os.ReadFile(file)
	if err != nil || string(text) != "dirs:\n  repos: ~/code\n" {
		t.Errorf("the file is %q (%v), want the directory as written, ~/code", text, err)
	}
}
