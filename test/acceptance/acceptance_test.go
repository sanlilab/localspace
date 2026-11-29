//go:build integration

// Package acceptance_test runs lo's end-to-end cases against the lo binary, real git repositories and Docker.
package acceptance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const shoppingTemplate = `
defaults: {ref: develop}
repos:
  booking-service: %[1]s/booking-service
  payment-service: %[1]s/payment-service
  customer-service: %[1]s/customer-service
  strapi: %[1]s/strapi
  frontend: %[1]s/frontend
services:
  booking:
    repo: booking-service
    port: 8080
    expose: true
    ready: /health
    env:
      DATABASE_URL: ${booking-db.url}
      PAYMENT_URL: ${payment.internal_url}
      CUSTOMER_URL: ${customer.internal_url}
  payment:
    repo: payment-service
    port: 8080
    ready: /health
    env:
      BOOKING_URL: ${booking.internal_url}
      BOOKING_DB_URL: ${booking-db.readonly_url}
  customer:
    repo: customer-service
    port: 8080
    ready: /health
    env:
      DATABASE_URL: ${customer-db.url}
  strapi:
    repo: strapi
    port: 1337
    ready: /health
    env:
      DATABASE_URL: ${strapi-db.url}
      APP_KEYS: ${secret:strapi/app_keys}
  frontend:
    repo: frontend
    run: process
    command: ./svc
    port: 3000
    expose: true
    ready: /health
    env:
      VITE_BOOKING_URL: ${booking.public_url}
      STRAPI_URL: ${strapi.internal_url}
resources:
  booking-db: {kind: postgres, version: 16, seed: seeds/booking.sql, readonly_role: true}
  customer-db: {kind: postgres, version: 16, seed: seeds/customer.sql}
  strapi-db: {kind: postgres, seed: seeds/strapi.sql}
`

const seed = "CREATE TABLE bookings (id serial PRIMARY KEY, note text);\nINSERT INTO bookings (note) VALUES ('seed');\n"

// shopping creates the five repositories, each a clone of a bare origin with svc and a Dockerfile on develop,
// and the shopping template with its seeds.
func (e *env) shopping() {
	t := e.t
	arch := docker(t, "version", "--format", "{{.Server.Arch}}")

	linuxSvc, hostSvc := filepath.Join(e.root, "svc-linux"), filepath.Join(e.root, "svc-host")
	build(t, linuxSvc, "./test/acceptance/testdata/svc", "linux", arch)
	build(t, hostSvc, "./test/acceptance/testdata/svc", "", "")

	for _, repo := range []string{"booking-service", "payment-service", "customer-service", "strapi", "frontend"} {
		origin, clone := filepath.Join(e.root, repo+".git"), filepath.Join(e.root, repo)
		git(t, e.root, "init", "--quiet", "--bare", "--initial-branch=develop", origin)
		git(t, e.root, "clone", "--quiet", origin, clone)

		bin := linuxSvc
		if repo == "frontend" {
			bin = hostSvc
		}

		copyFile(t, bin, filepath.Join(clone, "svc"), 0o755)
		writeFile(t, filepath.Join(clone, "Dockerfile"), "FROM alpine:3\nCOPY svc /svc\nENTRYPOINT [\"/svc\"]\n")
		git(t, clone, "add", ".")
		git(t, clone, "commit", "--quiet", "--message", "init")
		git(t, clone, "push", "--quiet", "origin", "develop")
	}

	dir := filepath.Join(e.templates, "shopping")
	for _, name := range []string{"booking", "customer", "strapi"} {
		writeFile(t, filepath.Join(dir, "seeds", name+".sql"), seed)
	}

	writeFile(t, filepath.Join(dir, "localspace.yaml"), fmt.Sprintf(shoppingTemplate, e.root))
}

// suite is the shared state of the cases of TestAcceptance, which run in order.
type suite struct {
	e             *env
	agentWorktree string
}

//nolint:paralleltest // the cases run in order on the same workspaces
func TestAcceptance(t *testing.T) {
	e := newEnv(t)
	e.shopping()

	t.Cleanup(func() {
		for _, ws := range []string{"shop-a", "shop-b", "shop-c"} {
			_, _, _ = e.lo("rm", ws, "--force")
		}
	})

	// The agent's branch of booking lives in the agent's own worktree (item 4).
	s := &suite{e: e, agentWorktree: filepath.Join(e.root, "agent-booking")}
	git(t, filepath.Join(e.root, "booking-service"), "worktree", "add", "--quiet", "-b", "feature/x", s.agentWorktree)

	// payment's fix/y exists only on origin, so shop-b gets an owned worktree of it (item 5).
	git(t, filepath.Join(e.root, "payment-service"), "push", "--quiet", "origin", "develop:refs/heads/fix/y")

	e.withStdin("local-only-keys", "secret", "set", "strapi/app_keys")

	cases := []struct {
		name string
		run  func(*testing.T)
	}{
		{"1 two workspaces run at once without port conflicts", s.twoWorkspaces},
		{"2 a write in shop-a stays in shop-a's database", s.isolatedData},
		{"3 payment reads booking's tables through the read-only role", s.readonlyRole},
		{"4 an agent's worktree is used in place and survives lo rm", s.agentWorktreeSurvives},
		{"5 lo rm refuses unsaved work, then removes everything", s.guardedRemove},
		{"6 ambiguous --match and a failed fetch stop before any worktree", s.refusals},
		{"7 a bad reference fails lo up before anything starts", s.badReference},
	}

	for _, c := range cases {
		if !t.Run(c.name, func(t *testing.T) {
			e.t = t
			c.run(t)
		}) {
			return
		}
	}
}

func (s *suite) twoWorkspaces(t *testing.T) {
	e := s.e
	e.must("new", "shop-a", "--template", "shopping", "booking=feature/x")
	e.must("new", "shop-b", "--template", "shopping", "payment=fix/y")
	e.must("up", "shop-a")
	e.must("up", "shop-b")

	seen := map[int]string{}

	for _, name := range []string{"shop-a", "shop-b"} {
		ws := e.workspace(name)
		if ws.Status != "up" {
			t.Fatalf("%s is %s: %s\n%s", name, ws.Status, strings.Join(ws.notRunning(), ", "), e.must("logs", name))
		}

		for _, svc := range ws.Services {
			if prev, taken := seen[svc.HostPort]; taken {
				t.Fatalf("port %d used by %s and %s/%s", svc.HostPort, prev, name, svc.Name)
			}

			seen[svc.HostPort] = name + "/" + svc.Name
		}

		if got := e.viaProxy(name, "frontend", "/health"); got != "ok" {
			t.Fatalf("%s frontend: %q", name, got)
		}
	}
}

func (s *suite) isolatedData(t *testing.T) {
	a, b := s.e.workspace("shop-a"), s.e.workspace("shop-b")

	call(t, "POST", a.port("booking"), "/bookings")

	if got := call(t, "GET", a.port("booking"), "/count"); got != "2" {
		t.Errorf("shop-a has %s bookings, want 2", got)
	}

	if got := call(t, "GET", b.port("booking"), "/count"); got != "1" {
		t.Errorf("shop-b has %s bookings, want 1", got)
	}
}

func (s *suite) readonlyRole(t *testing.T) {
	if got := call(t, "GET", s.e.workspace("shop-a").port("payment"), "/readonly"); got != "select=ok insert=denied" {
		t.Errorf("got %q", got)
	}
}

func (s *suite) agentWorktreeSurvives(t *testing.T) {
	path, owned := s.e.workspace("shop-a").source("booking-service")
	if path != s.agentWorktree || owned {
		t.Fatalf("booking source %s (owned %v), want %s not owned", path, owned, s.agentWorktree)
	}

	s.e.must("rm", "shop-a")

	if _, err := os.Stat(filepath.Join(s.agentWorktree, "svc")); err != nil {
		t.Fatalf("the agent's worktree is gone: %v", err)
	}
}

func (s *suite) guardedRemove(t *testing.T) {
	e := s.e
	ws := e.workspace("shop-b")

	worktree, owned := ws.source("payment-service")
	if !owned {
		t.Fatalf("payment worktree %s is not owned", worktree)
	}

	writeFile(t, filepath.Join(worktree, "notes.txt"), "wip")

	stdout, _, code := e.lo("rm", "shop-b", "--json")
	if code == 0 || !strings.Contains(stdout, `"conflict"`) || !strings.Contains(stdout, "notes.txt") {
		t.Fatalf("rm with an uncommitted file: exit %d\n%s", code, stdout)
	}

	label := "label=localspace.owner=" + ws.ID
	if docker(t, "ps", "-q", "--filter", label) == "" {
		t.Fatal("the refused rm stopped containers")
	}

	git(t, worktree, "add", "notes.txt")
	git(t, worktree, "commit", "--quiet", "--message", "notes")
	git(t, worktree, "push", "--quiet", "origin", "fix/y")
	e.must("rm", "shop-b")

	if left := docker(t, "ps", "-aq", "--filter", label); left != "" {
		t.Errorf("containers left: %s", left)
	}

	if left := docker(t, "volume", "ls", "-q", "--filter", label); left != "" {
		t.Errorf("volumes left: %s", left)
	}

	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Errorf("owned worktree %s left: %v", worktree, err)
	}

	if strings.Contains(e.must("ls", "--json"), `"shop-b"`) {
		t.Error("shop-b is still in state")
	}
}

func (s *suite) refusals(t *testing.T) {
	e := s.e
	customer := filepath.Join(e.root, "customer-service")
	git(t, customer, "branch", "feature/ABC-1-cart")
	git(t, customer, "branch", "fix/ABC-1")

	stdout, _, code := e.lo("new", "shop-x", "--template", "shopping", "--match", "ABC-1", "--json")
	if code == 0 || !strings.Contains(stdout, "feature/ABC-1-cart") || !strings.Contains(stdout, "fix/ABC-1") {
		t.Errorf("ambiguous match: exit %d\n%s", code, stdout)
	}

	strapi := filepath.Join(e.root, "strapi")
	git(t, strapi, "remote", "set-url", "origin", filepath.Join(e.root, "gone.git"))

	stdout, _, code = e.lo("new", "shop-x", "--template", "shopping", "--json")
	if code == 0 || !strings.Contains(stdout, `"unavailable"`) {
		t.Errorf("failed fetch: exit %d\n%s", code, stdout)
	}

	git(t, strapi, "remote", "set-url", "origin", filepath.Join(e.root, "strapi.git"))

	if _, err := os.Stat(filepath.Join(e.home, "worktrees", "shop-x")); !os.IsNotExist(err) {
		t.Errorf("a worktree was created: %v", err)
	}
}

func (s *suite) badReference(t *testing.T) {
	e := s.e
	file := filepath.Join(e.templates, "tiny", "localspace.yaml")
	tiny := fmt.Sprintf("defaults: {ref: develop}\nrepos: {frontend: %s/frontend}\n"+
		"services:\n  web: {repo: frontend, run: process, command: ./svc, port: 3000, env: {X: %%s}}\n", e.root)

	writeFile(t, file, fmt.Sprintf(tiny, "plain"))
	e.must("new", "shop-c", "--template", "tiny")

	for _, bad := range []string{"${nosuch.url}", "${web.public_url}"} {
		writeFile(t, file, fmt.Sprintf(tiny, `"`+bad+`"`))

		stdout, _, code := e.lo("up", "shop-c", "--json")
		if code == 0 || !strings.Contains(stdout, `"invalid"`) {
			t.Errorf("%s: exit %d\n%s", bad, code, stdout)
		}
	}

	if ws := e.workspace("shop-c"); ws.Status != "created" || ws.Sources[0].Path != "" {
		t.Errorf("something started: %+v", ws)
	}
}

func (e *env) withStdin(stdin string, args ...string) {
	e.t.Helper()

	cmd := e.command(args...)
	cmd.Stdin = strings.NewReader(stdin)

	if out, err := cmd.CombinedOutput(); err != nil {
		e.t.Fatalf("lo %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func copyFile(t *testing.T, from, to string, mode os.FileMode) {
	t.Helper()

	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}

	if err = os.WriteFile(to, b, mode); err != nil {
		t.Fatal(err)
	}
}
