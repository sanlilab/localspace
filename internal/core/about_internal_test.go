package core

import "testing"

// Release tags and build versions are written with and without a leading v; mixing them must not hide an update or
// call a release a development build.
func TestCompareReleaseAcceptsEitherVersionSpelling(t *testing.T) {
	t.Parallel()

	if update, note := compareRelease("0.1.0", "v0.2.0"); !update || note != "" {
		t.Fatalf("0.1.0 against v0.2.0: update=%v note=%q, want an update", update, note)
	}

	if update, _ := compareRelease("v0.2.0", "0.2.0"); update {
		t.Fatal("v0.2.0 against 0.2.0 reports an update")
	}

	if update, note := compareRelease("e2a06be-dirty", "v0.2.0"); update || note == "" {
		t.Fatalf("a development build: update=%v note=%q, want no update and a note", update, note)
	}
}
