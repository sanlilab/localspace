package template_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/core/template"
)

const sharedBackend = `external:
  api:
    from:
      - workspace: {template: backend, context: same}
      - {name: preprod, url: "https://api.preprod.acme.com", attrs: {key: preprod-key}}
    service: api
`

// writeTemplates writes files, by path under a new directory, and returns the directory.
func writeTemplates(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()

	for name, src := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

const frontend = `repos: {web: /tmp/web}
services:
  web:
    repo: web
    run: process
    command: "true"
    env:
      API: ${api.internal_url}
      KEY: ${api.key}
`

// Two templates that include one file get the same sources; the override of one, field by field, does not reach the
// other.
func TestAnOverrideOfAnIncludedPartStaysInItsTemplate(t *testing.T) {
	t.Parallel()

	root := writeTemplates(t, map[string]string{
		"_shared/backend.yaml":  sharedBackend,
		"plain/localspace.yaml": "include: [../_shared/backend.yaml]\n" + frontend,
		"tuned/localspace.yaml": "include: [../_shared/backend.yaml]\n" + frontend +
			"external:\n  api: {start: true, attrs: {extra: x}}\n",
	})

	load := func(name string) template.External {
		dir := filepath.Join(root, name)

		tpl, report, err := template.Load(dir, filepath.Join(dir, template.FileName), template.TemplateMode, builtins())
		if err != nil || len(report.Problems) > 0 {
			t.Fatalf("%s: %v %+v", name, err, report.Problems)
		}

		return tpl.External["api"]
	}

	plain, tuned := load("plain"), load("tuned")

	for name, e := range map[string]template.External{"plain": plain, "tuned": tuned} {
		if len(e.From) != 2 || e.Service != "api" || e.From[0].Workspace.Context != template.ContextSame {
			t.Errorf("%s: sources %+v service %q, want the two of the included file", name, e.From, e.Service)
		}
	}

	if plain.Start || len(plain.Attrs) > 0 {
		t.Errorf("plain: start %t attrs %v, want the override of tuned not to reach it", plain.Start, plain.Attrs)
	}

	if !tuned.Start || tuned.Attrs["extra"] != "x" {
		t.Errorf("tuned: start %t attrs %v, want its own override", tuned.Start, tuned.Attrs)
	}
}

// A mistake in an included file is reported with that file's path and line, and a template that includes a file may
// not take anything but external parts from it.
func TestAProblemInAnIncludedFileCarriesItsPathAndLine(t *testing.T) {
	t.Parallel()

	root := writeTemplates(t, map[string]string{
		"_shared/backend.yaml": `external:
  api:
    from:
      - workspace: {template: backend}
    service: api
services:
  x: {}
`,
		"app/localspace.yaml": "include: [../_shared/backend.yaml]\n" + frontend,
	})
	dir, shared := filepath.Join(root, "app"), filepath.Join(root, "_shared", "backend.yaml")

	_, report, err := template.Load(dir, filepath.Join(dir, template.FileName), template.TemplateMode, builtins())
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		line int
		msg  string
	}{
		{4, "a workspace source needs a ref"},
		{6, `an included file holds external parts only, not "services"`},
	}

	if len(report.Problems) != len(want) {
		t.Fatalf("got %d problems, want %d: %+v", len(report.Problems), len(want), report.Problems)
	}

	for i, w := range want {
		p := report.Problems[i]
		if p.File != shared || p.Line != w.line || !strings.Contains(p.Message, w.msg) ||
			!strings.HasPrefix(p.At(report.File), shared+":") {
			t.Errorf("problem %d: %s %q, want %s:%d %q", i, p.At(report.File), p.Message, shared, w.line, w.msg)
		}
	}
}
