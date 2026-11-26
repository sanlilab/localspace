package loghistory_test

import (
	"io"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/core/loghistory"
)

func archive(t *testing.T, s loghistory.Store, started time.Time, content string) {
	t.Helper()

	if err := s.Archive("shop-a", "booking", started, func(w io.Writer) error {
		_, err := io.WriteString(w, content)

		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, s loghistory.Store, id string) string {
	t.Helper()

	f, err := s.Open("shop-a", "booking", id)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = f.Close() }()

	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// A service that crashes and restarts often must keep the newest runs, not the oldest, and never one run's log
// under another's name; an empty run (a container gone before it was read) is not worth a row.
func TestArchiveKeepsTheNewestRuns(t *testing.T) {
	t.Parallel()

	s := loghistory.Store{Root: t.TempDir(), Keep: 2}
	start := time.Date(2026, 11, 26, 20, 0, 0, 0, time.UTC)

	for i, content := range []string{"one\n", "two\n", "", "three\n"} {
		archive(t, s, start.Add(time.Duration(i)*time.Minute), content)
	}

	runs, err := s.List("shop-a", "booking")
	if err != nil {
		t.Fatal(err)
	}

	if len(runs) != 2 || runs[0].ID != loghistory.RunID(start.Add(3*time.Minute)) ||
		runs[1].ID != loghistory.RunID(start.Add(time.Minute)) {
		t.Fatalf("got runs %+v, want the runs started at +3m and +1m, newest first", runs)
	}

	if got := read(t, s, runs[0].ID); got != "three\n" {
		t.Fatalf("newest run holds %q, want %q", got, "three\n")
	}

	// The ID comes from the API's URL; it must never reach outside the unit's runs.
	if _, err = s.Open("shop-a", "booking", "../../../etc/passwd"); err == nil {
		t.Fatal("a run ID that is a path opened a file")
	}
}
