//go:build integration

package acceptance_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// A dev server that binds "localhost" may listen on ::1 only; its public URL must still answer through the proxy,
// which dials the address readiness found.
//
//nolint:paralleltest // each test home has its own proxy container
func TestPublicURLReachesAServerOnIPv6Only(t *testing.T) {
	e := newEnv(t)

	t.Cleanup(func() { _, _, _ = e.lo("rm", "v6", "--force") })

	repo := filepath.Join(e.root, "site")
	git(t, e.root, "init", "--quiet", "--bare", "--initial-branch=develop", repo+".git")
	git(t, e.root, "clone", "--quiet", repo+".git", repo)
	writeFile(t, filepath.Join(repo, "index.html"), "hello from ::1\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "--quiet", "--message", "init")
	git(t, repo, "push", "--quiet", "origin", "develop")

	writeFile(t, filepath.Join(e.templates, "site", "localspace.yaml"), fmt.Sprintf(`
defaults: {ref: develop}
repos: {site: %s}
services:
  web:
    repo: site
    run: process
    command: python3 -m http.server --bind ::1 $PORT
    port: 8000
    expose: true
    ready: /
`, repo))

	e.must("new", "v6", "--template", "site")
	e.must("up", "v6")

	if got := e.viaProxy("v6", "web", "/index.html"); !strings.Contains(got, "hello from ::1") {
		t.Fatalf("got %q", got)
	}
}
