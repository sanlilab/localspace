package release_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/release"
)

// Release tags and build versions are written with and without a leading v; mixing them must not hide an update or
// call a release a development build.
func TestCompareAcceptsEitherVersionSpelling(t *testing.T) {
	t.Parallel()

	if update, note := release.Compare("0.1.0", "v0.2.0"); !update || note != "" {
		t.Fatalf("0.1.0 against v0.2.0: update=%v note=%q, want an update", update, note)
	}

	if update, _ := release.Compare("v0.2.0", "0.2.0"); update {
		t.Fatal("v0.2.0 against 0.2.0 reports an update")
	}

	for _, dev := range []string{"e2a06be-dirty", "dev", "v0.4.0-3-gabc1234", "v0.4.1-0.20261205224439-76587b004dee+dirty"} {
		if update, note := release.Compare(dev, "v0.5.0"); update || note == "" {
			t.Fatalf("development build %s: update=%v note=%q, want no update and a note", dev, update, note)
		}
	}
}

// The notice asks for the newest release once a day, whatever the answer, and never for a development build: a
// machine that is offline must not wait for the timeout in each command.
func TestNoticeAsksOnceADay(t *testing.T) {
	t.Parallel()

	var asks atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asks.Add(1)

		_, _ = fmt.Fprint(w, `{"tag_name": "v0.6.0", "html_url": "https://example.com/v0.6.0"}`)
	}))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	now := time.Now()

	if got := release.Notice(t.Context(), srv.URL, home, "v0.5.0-3-gabc1234", now); got != "" || asks.Load() != 0 {
		t.Fatalf("a development build: notice %q after %d asks", got, asks.Load())
	}

	want := "lo v0.6.0 is available (you have v0.5.0): lo self-update"
	if got := release.Notice(t.Context(), srv.URL, home, "v0.5.0", now); got != want {
		t.Fatalf("first command: notice %q, want %q", got, want)
	}

	if got := release.Notice(t.Context(), srv.URL, home, "v0.5.0", now.Add(time.Hour)); got != "" || asks.Load() != 1 {
		t.Fatalf("an hour later: notice %q after %d asks, want none after 1", got, asks.Load())
	}

	if got := release.Notice(
		t.Context(),
		srv.URL,
		home,
		"v0.5.0",
		now.Add(25*time.Hour),
	); got != want ||
		asks.Load() != 2 {
		t.Fatalf("a day later: notice %q after %d asks, want it after 2", got, asks.Load())
	}

	if newer := release.ReadCache(home).Newer("v0.6.0"); newer != nil {
		t.Fatalf("the cache calls v0.6.0 newer than v0.6.0: %v", newer)
	}
}
