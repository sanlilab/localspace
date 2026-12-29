package release_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/release"
)

// The dashboard shows only what a person wrote for the user, never the list of pull requests that GitHub adds.
func TestNotesReadsTheKindsAndSkipsTheRest(t *testing.T) {
	t.Parallel()

	body := "Intro\r\n\r\n## New\r\n\r\n- **Update from the dashboard.** See what is new,\r\n  then click `Update`.\r\n" +
		"- Only a title\r\n\r\n## Deprecated\n- **Old flag.** Use `--context`.\n\n## Removed\n- **Old command**\n\n" +
		"## What's Changed\n* feat: one by @someone\n- **Not a note.** Of GitHub.\n"
	want := []contract.ReleaseNote{
		{Kind: contract.NoteNew, Title: "Update from the dashboard", Text: "See what is new, then click `Update`."},
		{Kind: contract.NoteNew, Title: "Only a title"},
		{Kind: contract.NoteDeprecated, Title: "Old flag", Text: "Use `--context`."},
		{Kind: contract.NoteRemoved, Title: "Old command"},
	}

	if got := release.Notes(body); !slices.Equal(got, want) {
		t.Fatalf("notes:\n%+v\nwant:\n%+v", got, want)
	}
}

// A release whose notes the dashboard cannot read would show as one without notes.
func TestEveryReleaseFileHasNotesThatTheDashboardReads(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("../../releases/v*.md")
	if err != nil || len(files) == 0 {
		t.Fatalf("no release notes found: %v", err)
	}

	for _, file := range files {
		b, readErr := os.ReadFile(file)
		if readErr != nil {
			t.Fatal(readErr)
		}

		notes := release.Notes(string(b))
		if items := strings.Count("\n"+string(b), "\n- "); len(notes) != items || items == 0 {
			t.Errorf("%s has %d items, and %d of them are notes", file, items, len(notes))
		}

		for _, n := range notes {
			if n.Text == "" {
				t.Errorf("%s: the note %q has no bold title with a sentence after it", file, n.Title)
			}
		}
	}
}

// releases serves the tags, the first as the newest, and counts how often it is asked for the newest.
func releases(t *testing.T, tags ...string) (string, *atomic.Int32) {
	t.Helper()

	var asks atomic.Int32

	list := make([]map[string]any, 0, len(tags))
	for _, tag := range tags {
		list = append(list, map[string]any{
			"tag_name": tag, "body": "## Fixed\n\n- **A fix of " + tag + ".** It works.\n", "draft": tag == "v0.9.9",
		})
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v any = list
		if r.URL.Path == "/releases/latest" {
			asks.Add(1)

			v = list[0]
		}

		_ = json.NewEncoder(w).Encode(v)
	}))
	t.Cleanup(srv.Close)

	return srv.URL, &asks
}

func versions(news []contract.Release) string {
	all := make([]string, 0, len(news))
	for _, r := range news {
		all = append(all, fmt.Sprintf("%s(%d)", r.Version, len(r.Notes)))
	}

	return strings.Join(all, " ")
}

// Someone who skipped releases reads the notes of each of them, and the look that found them holds for a day.
func TestRefreshFindsTheNotesOfEachReleaseSinceTheUsers(t *testing.T) {
	t.Parallel()

	api, asks := releases(t, "v0.10.0", "v0.9.9", "v0.9.1", "v0.9.0", "v0.8.0")
	home, now := t.TempDir(), time.Now()

	release.Refresh(t.Context(), api, home, "v0.9.0", now)
	release.Refresh(t.Context(), api, home, "v0.9.0", now.Add(time.Hour))

	if got := versions(release.ReadCache(home).NewsFor("v0.9.0")); got != "v0.10.0(1) v0.9.1(1)" || asks.Load() != 1 {
		t.Fatalf("news %q after %d asks, want those since v0.9.0 after 1", got, asks.Load())
	}

	if got := versions(release.ReadCache(home).NewsFor("v0.10.0")); got != "" {
		t.Fatalf("news %q after the update, want none", got)
	}

	release.Refresh(t.Context(), api, t.TempDir(), "v0.9.0-3-gabc1234", now)

	if asks.Load() != 1 {
		t.Fatal("a development build looked for a newer release")
	}
}

// The dashboard's look must not swallow the line that a command prints, and the line must not leave the dashboard
// without the notes for a day.
func TestTheNoticeAndTheDashboardDoNotHideTheReleaseFromEachOther(t *testing.T) {
	t.Parallel()

	api, asks := releases(t, "v0.10.0", "v0.9.0")
	now := time.Now()

	home := t.TempDir()
	release.Refresh(t.Context(), api, home, "v0.9.0", now)

	if got := release.Notice(t.Context(), api, home, "v0.9.0", now.Add(time.Minute)); got == "" || asks.Load() != 1 {
		t.Fatalf("after the dashboard's look: notice %q after %d asks, want it after 1", got, asks.Load())
	}

	home = t.TempDir()
	_ = release.Notice(t.Context(), api, home, "v0.9.0", now)

	if got := versions(release.ReadCache(home).NewsFor("v0.9.0")); got != "v0.10.0(1)" {
		t.Fatalf("news after the notice: %q", got)
	}

	release.Refresh(t.Context(), api, home, "v0.9.0", now.Add(time.Minute))

	if cache := release.ReadCache(home); len(cache.News) != 1 {
		t.Fatalf("the dashboard did not read the notes after the notice: %+v", cache)
	}
}
