package source_test

import (
	"testing"

	"github.com/sanlilab/localspace/internal/core/source"
)

// A git hook runs with GIT_DIR set to the repository it runs for. lo run from one, such as `lo up` in a post-checkout
// hook, must still read the repository it names, not the hook's.
func TestGitReadsTheRepositoryItNamesUnderAHook(t *testing.T) {
	root := t.TempDir()
	repo := newRepo(t, root, "booking-service")
	hooked := newRepo(t, root, "elsewhere")
	git(t, hooked, "commit", "--quiet", "--allow-empty", "--message", "second")

	want, err := source.Head(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("GIT_DIR", hooked+"/.git")

	got, err := source.Head(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}

	if got != want {
		t.Errorf("Head(%s) = %s under GIT_DIR of another repository; want %s", repo, got, want)
	}
}
