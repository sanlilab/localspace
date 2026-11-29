package draft_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/draft"
	"github.com/sanlilab/localspace/internal/core/template"
)

const (
	nest  = `{"scripts": {"start:dev": "nest start --watch"}, "dependencies": {"@nestjs/core": "^11"}}`
	vite  = `{"scripts": {"dev": "vite"}, "devDependencies": {"vite": "^7"}}`
	expre = `{"scripts": {"dev": "node --watch server.js"}, "dependencies": {"express": "^5"}}`
)

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func gitDir() *fstest.MapFile { return file("ref: refs/heads/main\n") }

// A draft is useful only if lo reads it as the template it describes: every case decodes the YAML and runs the
// template's own validation, so a draft that lo new would refuse fails here.
func TestDraftReadsComposeEnvAndWorkspaces(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		files fstest.MapFS
		check func(t *testing.T, got template.Template)
	}{
		{
			// Compose's databases must become resources the service references, or every workspace would share
			// the one database compose runs.
			name: "compose with postgres and redis",
			files: fstest.MapFS{
				".git/HEAD":    gitDir(),
				"package.json": file(nest),
				"compose.yaml": file(`services:
  booking:
    build: .
    ports: ["8080:3000"]
    environment:
      DATABASE_URL: postgres://booking:secret@booking-db:5432/booking
      REDIS_URL: redis://cache:6379
      LOG_LEVEL: debug
  booking-db:
    image: postgres:16-alpine
    ports: ["5432:5432"]
  cache:
    image: redis:7
`),
			},
			check: func(t *testing.T, got template.Template) {
				t.Helper()
				want(t, got.Resources["booking-db"], template.Resource{Kind: "postgres", Version: 16})
				want(t, got.Resources["cache"], template.Resource{Kind: "redis", Version: 7})

				s := got.Services["booking"]
				want(t, s.Port, 3000)
				want(t, s.Env["DATABASE_URL"], "${booking-db.url}")
				want(t, s.Env["REDIS_URL"], "${cache.url}")
				want(t, s.Env["LOG_LEVEL"], "debug")
			},
		},
		{
			// A localhost URL in .env is one developer's port; left as it is, every workspace would call the same
			// process. The browser's variable needs the public address and the target exposed.
			name: "env localhost URLs resolved to the service on that port",
			files: fstest.MapFS{
				"booking-service/.git/HEAD":    gitDir(),
				"booking-service/package.json": file(nest),
				"booking-service/.env.example": file(
					"PORT=8080\nPAYMENT_URL=http://localhost:8081\nAPP_NAME=booking\n",
				),
				"payment-service/.git/HEAD":         gitDir(),
				"payment-service/package.json":      file(expre),
				"payment-service/.env":              file("PORT=8081\n"),
				"frontend/.git/HEAD":                gitDir(),
				"frontend/package.json":             file(vite),
				"frontend/.env.example":             file("VITE_PAYMENT_URL=http://localhost:8081/api\n"),
				"frontend/node_modules/x/.git/HEAD": gitDir(),
			},
			check: func(t *testing.T, got template.Template) {
				t.Helper()
				want(t, got.Services["booking"].Env, map[string]string{"PAYMENT_URL": "${payment.internal_url}"})
				want(t, got.Services["frontend"].Env["VITE_PAYMENT_URL"], "${payment.public_url}/api")
				want(t, got.Services["payment"].Expose, true)
				want(t, got.Services["payment"].Port, 8081)
				want(t, len(got.Repos), 3)
			},
		},
		{
			// A monorepo is one repository but several services; drafting it as one would start nothing.
			name: "monorepo through pnpm-workspace.yaml",
			files: fstest.MapFS{
				".git/HEAD":                gitDir(),
				"package.json":             file(`{"private": true}`),
				"pnpm-lock.yaml":           file(""),
				"pnpm-workspace.yaml":      file("packages:\n  - apps/*\n  - packages/*\n"),
				"apps/web/package.json":    file(vite),
				"apps/api/package.json":    file(nest),
				"packages/ui/package.json": file(`{"name": "ui", "main": ""}`),
			},
			check: func(t *testing.T, got template.Template) {
				t.Helper()
				want(t, len(got.Services), 2)
				want(t, got.Services["web"].Dir, "apps/web")
				want(t, got.Services["api"].Dir, "apps/api")
				want(t, got.Services["api"].Repo, "shop")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := run(t, tc.files)
			tc.check(t, decode(t, res.YAML))
			validate(t, res.YAML)
		})
	}
}

// A guess written without its comment is a value nobody reviews: an assumed port must carry its reason in the file.
func TestDraftMarksAGuessInTheFile(t *testing.T) {
	t.Parallel()

	res := run(t, fstest.MapFS{".git/HEAD": gitDir(), "package.json": file(vite)})

	if !strings.Contains(string(res.YAML), "port: 5173 # lo init: no port found, vite's default\n") {
		t.Fatalf("the assumed port is not marked:\n%s", res.YAML)
	}

	if res.Guesses != strings.Count(string(res.YAML), "# lo init: ") {
		t.Fatalf("Guesses = %d for:\n%s", res.Guesses, res.YAML)
	}

	validate(t, res.YAML)
}

// lo init promises to read only the directory it runs in: a compose build context outside it is left out, and the
// FS rooted there is never asked for anything above it.
func TestDraftNeverReadsOutsideItsDirectory(t *testing.T) {
	t.Parallel()

	files := &recording{fsys: fstest.MapFS{
		".git/HEAD":    gitDir(),
		"package.json": file(nest),
		"compose.yaml": file("services:\n  app:\n    build: .\n  other:\n    build: ../sibling\n"),
	}}

	res := run(t, files)

	if got := decode(t, res.YAML).Services; len(got) != 1 || got["app"].Repo != "shop" {
		t.Fatalf("services = %v, want only app", got)
	}

	for _, name := range files.names() {
		if !fs.ValidPath(name) {
			t.Fatalf("opened %q, outside the directory", name)
		}
	}

	left := false
	for _, s := range res.Steps {
		left = left || s.Status == contract.DraftGuess && strings.Contains(s.Text, "../sibling")
	}

	if !left {
		t.Fatalf("no step says ../sibling was left out: %v", res.Steps)
	}
}

func run(t *testing.T, fsys fs.FS) draft.Result {
	t.Helper()

	res, err := draft.Make(fsys, draft.Input{
		Name: "shop",
		Root: "/home/dev/code/shop",
		Home: "/home/dev",
		Now:  time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	return res
}

func decode(t *testing.T, src []byte) template.Template {
	t.Helper()

	var got template.Template
	if err := yaml.Unmarshal(src, &got); err != nil {
		t.Fatalf("%v in:\n%s", err, src)
	}

	return got
}

func validate(t *testing.T, src []byte) {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "shop")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, template.FileName), src, 0o600); err != nil {
		t.Fatal(err)
	}

	report, err := template.Validate(dir, template.KindMap{
		"postgres": {"url", "readonly_url", "host", "port", "name"}, "redis": {"url"}, "mongo": {"url"}, "s3": {"url"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(report.Problems) > 0 {
		t.Fatalf("the draft does not validate: %+v\n%s", report.Problems, src)
	}
}

func want[T any](t *testing.T, got, expected T) {
	t.Helper()

	if g, e := yamlOf(t, got), yamlOf(t, expected); g != e {
		t.Fatalf("got %s, want %s", g, e)
	}
}

func yamlOf(t *testing.T, v any) string {
	t.Helper()

	b, err := yaml.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// recording is an FS that remembers every name it was asked to open.
type recording struct {
	fsys fs.FS
	mu   sync.Mutex
	seen []string
}

func (r *recording) Open(name string) (fs.File, error) {
	r.mu.Lock()
	r.seen = append(r.seen, name)
	r.mu.Unlock()

	return r.fsys.Open(name)
}

func (r *recording) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.seen...)
}
