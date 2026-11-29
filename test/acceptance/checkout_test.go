//go:build integration

package acceptance_test

import (
	"fmt"
	"path/filepath"
	"testing"
)

// Apps with a hard-coded port or an OAuth callback URL need the template's own port; lo checkout must move it
// from one workspace to the next.
//
//nolint:paralleltest // the canonical port is one per machine
func TestCheckoutMovesTheCanonicalPort(t *testing.T) {
	e := newEnv(t)
	e.shopping()

	t.Cleanup(func() {
		for _, ws := range []string{"shop-a", "shop-b"} {
			_, _, _ = e.lo("rm", ws, "--force")
		}
	})

	const canonical = 18911

	writeFile(t, filepath.Join(e.templates, "solo", "localspace.yaml"), fmt.Sprintf(`
defaults: {ref: develop}
repos: {frontend: %s/frontend}
services:
  web: {repo: frontend, run: process, command: ./svc, port: %d, ready: /health}
`, e.root, canonical))

	for _, ws := range []string{"shop-a", "shop-b"} {
		e.must("new", ws, "--template", "solo")
		e.must("up", ws)
		e.must("checkout", ws, "--yes")

		if got := callEventually(t, canonical, "/env/LOCALSPACE_WORKSPACE"); got != ws {
			t.Fatalf("after lo checkout %s, port %d answers from %q", ws, canonical, got)
		}
	}
}
