package selfupdate_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sanlilab/localspace/internal/core/selfupdate"
	"github.com/sanlilab/localspace/internal/release"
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
}

func newUpdater(t *testing.T) updater {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("the downloaded lo is a shell script")
	}

	asset := release.BinaryAsset(runtime.GOOS, runtime.GOARCH)
	u := updater{t: t, sum: &atomic.Value{}}
	u.sum.Store(strings.Repeat("0", 64))

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	mux.HandleFunc("GET /releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"tag_name": "v0.6.0", "assets": [{"name": %q, "url": %q}, {"name": %q, "url": %q}]}`,
			asset, srv.URL+"/assets/1", release.ChecksumsFile, srv.URL+"/assets/2")
	})
	mux.HandleFunc("GET /assets/1", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, newLo) })
	mux.HandleFunc("GET /assets/2", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "%s  %s\n", u.sum.Load(), asset)
	})

	u.api = srv.URL

	return u
}

// vouch makes the release's checksums vouch for the download.
func (u updater) vouch() {
	hash := sha256.Sum256([]byte(newLo))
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

	return selfupdate.Run(u.t.Context(), selfupdate.Options{
		API: u.api, Version: "v0.5.0", Home: u.t.TempDir(), Exe: exe,
		Restart: func(context.Context) []string { return nil },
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
