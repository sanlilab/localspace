//go:build integration

package acceptance_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Two booking changes against one customer at develop must run one customer, which outlives the first workspace
// removed and cannot be removed while another workspace uses it.
//
//nolint:paralleltest // the proxy container is one per machine, shared with the other acceptance tests
func TestSharedServiceRunsOnceAndOutlivesItsFirstUser(t *testing.T) {
	e := newEnv(t)
	e.shopping()

	t.Cleanup(func() {
		for _, ws := range []string{"shop-a", "shop-b"} {
			_, _, _ = e.lo("rm", ws, "--force")
		}

		_, _, _ = e.lo("shared", "rm", "customer@develop", "--force")
	})

	writeFile(t, filepath.Join(e.templates, "pair", "localspace.yaml"), fmt.Sprintf(`
defaults: {ref: develop}
repos: {customer-service: %[1]s/customer-service, frontend: %[1]s/frontend}
services:
  customer:
    repo: customer-service
    port: 8080
    shareable: true
    ready: /health
    env: {DATABASE_URL: "${customer-db.url}"}
  web:
    repo: frontend
    run: process
    command: ./svc
    port: 3000
    ready: /health
    env: {CUSTOMER_URL: "${customer.internal_url}"}
resources:
  customer-db: {kind: postgres, version: 16, seed: seed.sql}
`, e.root))
	writeFile(t, filepath.Join(e.templates, "pair", "seed.sql"), seed)

	// Customer containers of a localspace in real use on this machine are not this test's.
	all := func() []string {
		return strings.Fields(docker(t, "ps", "-q", "--filter", "label=localspace.unit=customer"))
	}
	others := all()

	for _, ws := range []string{"shop-a", "shop-b"} {
		e.must("new", ws, "--template", "pair", "--share", "customer")
		e.must("up", ws)
	}

	customers := func() []string {
		return slices.DeleteFunc(all(), func(id string) bool { return slices.Contains(others, id) })
	}

	if got := customers(); len(got) != 1 {
		t.Fatalf("%d customer containers run, want 1", len(got))
	}

	b := e.workspace("shop-b")
	if got := call(t, "GET", b.port("web"), "/env/CUSTOMER_URL"); !strings.HasPrefix(got, "http://127.0.0.1:") {
		t.Fatalf("shop-b's web reaches customer at %q", got)
	}

	e.must("rm", "shop-a")

	if got := customers(); len(got) != 1 {
		t.Fatalf("after lo rm shop-a, %d customer containers run, want 1", len(got))
	}

	stdout, _, code := e.lo("shared", "rm", "customer@develop", "--json")
	if code == 0 || !strings.Contains(stdout, `"conflict"`) || !strings.Contains(stdout, "shop-b") {
		t.Fatalf("shared rm while shop-b uses it: exit %d\n%s", code, stdout)
	}

	e.must("rm", "shop-b")
	e.must("shared", "rm", "customer@develop")

	if got := customers(); len(got) != 0 {
		t.Fatalf("after lo shared rm, %d customer containers run", len(got))
	}
}
