package selfupdate_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/release"
	"github.com/sanlilab/localspace/internal/selfupdate"
)

const (
	oldLo = "#!/bin/sh\necho localspace v0.5.0\n"
	newLo = "#!/bin/sh\necho localspace v0.6.0 go1 test\n"
)

// updater is a release v0.6.0 with a lo for this machine whose checksum a test changes, and the update from v0.5.0.
type updater struct {
	t   *testing.T
	api string
	sum *atomic.Value
	// lo is the downloaded lo.
	lo string
}

func newUpdater(t *testing.T) updater {
	t.Helper()

	return updaterOf(t, newLo)
}

// updaterOf is newUpdater with lo as the downloaded lo.
func updaterOf(t *testing.T, lo string) updater {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("the downloaded lo is a shell script")
	}

	asset := release.BinaryAsset(runtime.GOOS, runtime.GOARCH)
	u := updater{t: t, sum: &atomic.Value{}, lo: lo}
	u.sum.Store(strings.Repeat("0", 64))

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	mux.HandleFunc("GET /releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w,
			`{"tag_name": "v0.6.0", "assets": [{"name": %q, "url": %q, "size": %d}, {"name": %q, "url": %q}]}`,
			asset, srv.URL+"/assets/1", len(lo), release.ChecksumsFile, srv.URL+"/assets/2")
	})
	mux.HandleFunc("GET /assets/1", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, lo) })
	mux.HandleFunc("GET /assets/2", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "%s  %s\n", u.sum.Load(), asset)
	})

	u.api = srv.URL

	return u
}

// vouch makes the release's checksums vouch for the download.
func (u updater) vouch() {
	hash := sha256.Sum256([]byte(u.lo))
	u.sum.Store(hex.EncodeToString(hash[:]))
}

// install writes a lo of v0.5.0 into dir/path and returns it.
func (u updater) install(dir ...string) string {
	u.t.Helper()

	path := filepath.Join(append([]string{u.t.TempDir()}, dir...)...)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		u.t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(oldLo), 0o700); err != nil {
		u.t.Fatal(err)
	}

	return path
}

func (u updater) run(exe string) (selfupdate.Result, error) {
	u.t.Helper()

	return u.runWith(exe, func(context.Context, string) (bool, error) { return false, nil })
}

// runWith is run with dashboard as what restarts the dashboard.
func (u updater) runWith(
	exe string, dashboard func(context.Context, string) (bool, error),
) (selfupdate.Result, error) {
	u.t.Helper()

	return selfupdate.Run(u.t.Context(), selfupdate.Options{
		API: u.api, Version: "v0.5.0", Home: u.t.TempDir(), Exe: exe,
		Restart: func(context.Context) []string { return nil }, Dashboard: dashboard,
	})
}

func TestSelfUpdateLeavesLoAloneWhenTheChecksumsDoNotVouchForTheDownload(t *testing.T) {
	t.Parallel()

	u := newUpdater(t)
	exe := u.install("lo")

	if _, err := u.run(exe); err == nil {
		t.Fatal("a download that the checksums do not vouch for replaced lo")
	}

	if got, _ := os.ReadFile(exe); string(got) != oldLo {
		t.Fatalf("a refused download changed lo: %q", got)
	}
}

func TestSelfUpdateReplacesLoAndKeepsItsMode(t *testing.T) {
	t.Parallel()

	u := newUpdater(t)
	u.vouch()

	exe := u.install("lo")

	res, err := u.run(exe)
	if err != nil || !res.Updated {
		t.Fatalf("update: %+v, %v", res, err)
	}

	got, _ := os.ReadFile(exe)
	info, statErr := os.Stat(exe)

	if string(got) != newLo || statErr != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("after the update: content %q, mode %v (%v)", got, info.Mode(), statErr)
	}
}

// The bar of the terminal and of the dashboard must only grow, tell the download as it comes, and reach the last step.
func TestSelfUpdateTellsItsProgress(t *testing.T) {
	t.Parallel()

	u := newUpdater(t)
	u.vouch()

	var told []contract.UpdateProgress

	_, err := selfupdate.Run(t.Context(), selfupdate.Options{
		API: u.api, Version: "v0.5.0", Home: t.TempDir(), Exe: u.install("lo"),
		Restart:   func(context.Context) []string { return nil },
		Dashboard: func(context.Context, string) (bool, error) { return false, nil },
		Progress:  func(p contract.UpdateProgress) { told = append(told, p) },
	})
	if err != nil {
		t.Fatal(err)
	}

	grows := slices.IsSortedFunc(told, func(a, b contract.UpdateProgress) int { return a.Percent - b.Percent })
	steps := make([]contract.UpdateStep, 0, len(told))

	for _, p := range told {
		steps = append(steps, p.Step)
	}

	want := []contract.UpdateStep{
		contract.UpdateDownload, contract.UpdateCheck, contract.UpdateInstall, contract.UpdatePlugins,
		contract.UpdateRestart,
	}
	downloaded := slices.Contains(told, contract.UpdateProgress{Step: contract.UpdateDownload, Percent: 90})

	if !grows || !downloaded || !slices.Equal(slices.Compact(steps), want) {
		t.Fatalf("told %+v, want a growing percent through %v", told, want)
	}
}

// A dashboard that runs keeps the old lo until it restarts, so its pages stay the old ones. The update has the new lo
// serve them, and says so. A dashboard that does not restart does not undo the update.
func TestSelfUpdateRestartsTheDashboardWithTheNewLo(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		ran  bool
		err  error
		want string
	}{
		{"running", true, nil, "the dashboard runs the new version now"},
		{"not running", false, nil, ""},
		{"stuck", true, errors.New("it holds its lock"), "it holds its lock"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			u := newUpdater(t)
			u.vouch()

			var served string

			res, err := u.runWith(u.install("lo"), func(_ context.Context, exe string) (bool, error) {
				b, readErr := os.ReadFile(exe)
				served = string(b)

				return tc.ran, errors.Join(tc.err, readErr)
			})
			if err != nil || !res.Updated {
				t.Fatalf("update: %+v, %v", res, err)
			}

			if served != newLo {
				t.Errorf("the dashboard restarted with %q, want the new lo", served)
			}

			notes := strings.Join(res.Notes, "\n")
			if !strings.Contains(notes, tc.want) || (tc.want == "") != (notes == "") {
				t.Errorf("notes %q, want %q", notes, tc.want)
			}
		})
	}
}

// The new lo must say the version of the release, not one that only contains it: v10.6.0 is not v0.6.0, and a
// build of v1.2.10 was taken for v1.2.1.
func TestSelfUpdateLeavesLoAloneWhenTheDownloadSaysAnotherVersion(t *testing.T) {
	t.Parallel()

	u := updaterOf(t, "#!/bin/sh\necho localspace v10.6.0 go1 test\n")
	u.vouch()

	exe := u.install("lo")

	if res, err := u.run(exe); err == nil || res.Updated {
		t.Fatalf("a lo that says v10.6.0 replaced lo for the release v0.6.0: %+v, %v", res, err)
	}

	if got, _ := os.ReadFile(exe); string(got) != oldLo {
		t.Fatalf("a refused download changed lo: %q", got)
	}
}

// brew replaces a lo of a Homebrew Cellar, and lo must not replace it behind brew's back.
func TestSelfUpdateLeavesAHomebrewLoToBrew(t *testing.T) {
	t.Parallel()

	u := newUpdater(t)
	u.vouch()

	exe := u.install("Cellar", "localspace", "0.5.0", "bin", "localspace")

	if _, err := u.run(exe); err == nil || !strings.Contains(err.Error(), "brew upgrade localspace") {
		t.Fatalf("a lo of a Homebrew Cellar: %v", err)
	}

	if got, _ := os.ReadFile(exe); string(got) != oldLo {
		t.Fatalf("a lo of a Homebrew Cellar changed: %q", got)
	}
}
