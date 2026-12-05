package template_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/core/template"
)

// builtins are the attributes of lo's built-in resource kinds, as their providers declare them; the core passes
// the installed providers to the checker.
func builtins() template.KindMap {
	return template.KindMap{
		"postgres": {"url", "readonly_url", "host", "port", "name"},
		"redis":    {"url"},
		"mongo":    {"url", "host", "port", "name"},
		"s3":       {"url", "host", "port", "bucket", "region", "access_key", "secret_key"},
		"volume":   {"name"},
	}
}

// The shopping template uses every part of the template format; if it stops validating, the format changed under it.
func TestShoppingExampleIsValid(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/shopping", builtins())
	if err != nil {
		t.Fatal(err)
	}

	if len(report.Problems) != 0 {
		t.Errorf("problems: %+v", report.Problems)
	}
}

// Typical mistakes must all be reported in one run, each at its line, before anything starts. The misspelt
// "exspose" also leaves booking unexposed, so the frontend's public_url is reported too; an image service has no
// source, so a repo or an install on it is a mistake. A depends_on cycle is reported once.
func TestMistakesAreReportedAtTheirLines(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/broken", builtins())
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		line int
		msg  string
	}{
		{11, `unknown field "exspose"`},
		{13, `unknown service or resource "booking-bd"`},
		{21, `public_url needs service "booking" to have expose: true`},
		{22, `websocket_url needs service "booking" to have expose: true`},
		{25, `repo is for services built from a source`},
		{26, `install is for services built from a source`},
		{30, `install is for a process`},
		{31, `unknown service or resource "cache"`},
		{31, `cycle: api -> queue -> api`},
		{41, `unknown resource kind "mongodb"`},
	}

	if len(report.Problems) != len(want) {
		t.Fatalf("got %d problems, want %d: %+v", len(report.Problems), len(want), report.Problems)
	}

	for i, w := range want {
		p := report.Problems[i]
		if p.Line != w.line || !strings.Contains(p.Message, w.msg) {
			t.Errorf("problem %d: got line %d %q, want line %d %q", i, p.Line, p.Message, w.line, w.msg)
		}
	}
}

// A resource kind a plugin provides is as usable as a built-in one: accepted, and its references checked against
// the attributes the plugin declares.
func TestAPluginsResourceKindIsCheckedLikeABuiltIn(t *testing.T) {
	t.Parallel()

	kinds := builtins()
	kinds["mysql"] = []string{"url", "host"}

	for _, tc := range []struct {
		ref, problem string
	}{
		{"${db.url}", ""},
		{"${db.dsn}", `mysql resource "db" has no dsn; use url, host`},
	} {
		dir := t.TempDir()
		src := "services:\n  web: {image: nginx, env: {DB: \"" + tc.ref + "\"}}\nresources:\n  db: {kind: mysql}\n"

		if err := os.WriteFile(filepath.Join(dir, template.FileName), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}

		report, err := template.Validate(dir, kinds)
		if err != nil {
			t.Fatal(err)
		}

		var got string
		if len(report.Problems) > 0 {
			got = report.Problems[0].Message
		}

		if len(report.Problems) > 1 || !strings.Contains(got, tc.problem) || (tc.problem == "") != (got == "") {
			t.Errorf("%s: problems %+v, want %q", tc.ref, report.Problems, tc.problem)
		}
	}
}

// A template with remotes: every form validates, and a reference reads an attribute that a remote gives.
func TestRemotesValidate(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/remotes", builtins())
	if err != nil {
		t.Fatal(err)
	}

	if len(report.Problems) != 0 {
		t.Errorf("problems: %+v", report.Problems)
	}
}

// Remotes that cannot work are reported at their lines: no URL, a URL without a scheme, a missing attribute, a
// default that names no remote, a remote named like a service, a name that is no DNS label, a reference to an
// attribute nothing gives.
func TestRemoteMistakesAreReportedAtTheirLines(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/remotes-broken", builtins())
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		line int
		msg  string
	}{
		{10, `port is a built-in attribute of a service`},
		{13, `remote "staging" needs a url`},
		{13, `remote "staging" of booking gives no api_key, which booking has`},
		{15, `url "booking.qa.acme.com" is not a URL with a scheme`},
		{18, `"Prod" must be lowercase letters`},
		{18, `remote "Prod" of booking gives no api_key, which booking has`},
		{22, `a remote or an attribute may use`},
		{23, `default names "prod", which is not a remote of booking`},
		{27, `service "booking" has no token`},
		{29, `remote "stripe" has no token`},
		{37, `remote of booking-db gives no readonly_url`},
		{41, `a volume holds files in this machine's engine`},
		{45, `"payment" is external and also a service or resource`},
	}

	for i, w := range want {
		if i >= len(report.Problems) {
			t.Errorf("missing problem at line %d: %s", w.line, w.msg)

			continue
		}

		if p := report.Problems[i]; p.Line != w.line || !strings.Contains(p.Message, w.msg) {
			t.Errorf("problem %d: got line %d %q, want line %d %q", i, p.Line, p.Message, w.line, w.msg)
		}
	}

	if len(report.Problems) != len(want) {
		t.Errorf("got %d problems, want %d: %+v", len(report.Problems), len(want), report.Problems)
	}
}

// External parts whose sources cannot work are reported at their lines: a url beside from, a source that is a
// workspace and a url, a workspace source without its template, ref: same with several repos and no repo, repo with a
// fixed ref, two sources of one name, a workspace source with no service, start without a workspace source, and an
// attribute that a remote source does not give, and a workspace source that gives a ref and a context, a context
// that is not a name, or neither.
func TestExternalMistakesAreReportedAtTheirLines(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/external-broken", builtins())
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		line int
		msg  string
	}{
		{10, `a source of "search" has no token`},
		{14, `api lists its sources in from, so a url and its ready go on a source`},
		{14, `api reaches a service of a workspace; name it in service`},
		{16, `a source is a workspace or a url, not both`},
		{18, `a workspace source needs the template of the workspace`},
		{19, `ref: same reads the branch of one repo; name it in repo, one of api, web`},
		{20, `repo says whose branch ref: same reads; ref main needs none`},
		{23, `api names two sources "staging"`},
		{26, `service, start and create go with a workspace source in from`},
		{31, `a workspace source matches by ref or by context, not both`},
		{32, `"ABC 1" is not a context`},
		{33, `a workspace source needs a ref`},
	}

	if len(report.Problems) != len(want) {
		t.Fatalf("got %d problems, want %d: %+v", len(report.Problems), len(want), report.Problems)
	}

	for i, w := range want {
		if p := report.Problems[i]; p.Line != w.line || !strings.Contains(p.Message, w.msg) {
			t.Errorf("problem %d: got line %d %q, want line %d %q", i, p.Line, p.Message, w.line, w.msg)
		}
	}
}

// Container options that cannot work are reported at their lines: on a process, an unknown platform, args beside
// command, a relative working_dir, a published port twice or equal to the service's, a volume with both sources or a
// relative target, a capability off the list, a oneshot with a port, a reference to a port nothing publishes, and a
// resource image on a volume or that is no image reference.
func TestContainerMistakesAreReportedAtTheirLines(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/container-broken", builtins())
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		line int
		msg  string
	}{
		{8, `platform needs a container`},
		{11, `platform "windows/amd64" is not linux/amd64 or linux/arm64`},
		{13, `use command or args`},
		{14, `working_dir "app" must be an absolute path`},
		{16, `publish 80 is the service's port`},
		{16, `publish lists 9090 twice`},
		{18, `a volume mounts a host path in source, or a named volume in volume`},
		{19, `target "data" must be an absolute path`},
		{20, `cap_add "SYS_ADMIN" is not one of`},
		{24, `a oneshot runs to completion and answers nothing; it takes no port`},
		{26, `service "worker" does not publish 1234`},
		{29, `a volume runs no server; image is for a resource that runs an instance`},
		{30, `image "bad image" is not an image reference`},
	}

	if len(report.Problems) != len(want) {
		t.Fatalf("got %d problems, want %d: %+v", len(report.Problems), len(want), report.Problems)
	}

	for i, w := range want {
		if p := report.Problems[i]; p.Line != w.line || !strings.Contains(p.Message, w.msg) {
			t.Errorf("problem %d: got line %d %q, want line %d %q", i, p.Line, p.Message, w.line, w.msg)
		}
	}
}

// Restart, health, requires and limits values that cannot work are reported at their lines: an unknown policy,
// durations that are not positive, counts under 1, a oneshot, a health check with no port to ask, a requirement
// that is not exactly one thing or has a version that is no constraint, and limits that are no size or no CPUs.
func TestSupervisionMistakesAreReportedAtTheirLines(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/supervision-broken", builtins())
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		line int
		msg  string
	}{
		{9, `unknown restart policy "always"`},
		{9, `delay "soon" is not a duration`},
		{9, `window must be more than zero`},
		{9, `max must be 1 or more`},
		{10, `every must be more than zero`},
		{10, `timeout "2" is not a duration`},
		{10, `retries must be 1 or more`},
		{15, `health needs a port to check`},
		{19, `restart is for a service that keeps running`},
		{20, `health is for a service that keeps running`},
		{31, `exactly one of them`},
		{32, `version goes with a bin or a lib`},
		{33, `version "soon" is not a constraint`},
		{34, `memory "lots" is not a size`},
		{34, `cpus must be more than zero`},
	}

	if len(report.Problems) != len(want) {
		t.Fatalf("got %d problems, want %d: %+v", len(report.Problems), len(want), report.Problems)
	}

	for i, w := range want {
		if p := report.Problems[i]; p.Line != w.line || !strings.Contains(p.Message, w.msg) {
			t.Errorf("problem %d: got line %d %q, want line %d %q", i, p.Line, p.Message, w.line, w.msg)
		}
	}
}

// Watch and packages that cannot work are reported at their lines: globs that leave the repository or are no
// pattern, a watch on a oneshot or an image, a package of an unknown repo or outside its repo, and consumers that
// do not exist or run an image.
func TestWatchAndPackageMistakesAreReportedAtTheirLines(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/packages-broken", builtins())
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		line int
		msg  string
	}{
		{10, `glob "../../../escape.lock" must stay inside the repository`},
		{10, `glob "[x" is not a pattern`},
		{15, `a oneshot runs to completion; watch is for a service that keeps running`},
		{18, `watch is for services built from a source`},
		{23, `path "../elsewhere" must stay inside the repository`},
		{24, `"cache" runs the image redis:8`},
		{24, `unknown service "ghost"`},
		{26, `unknown repo "nope"`},
		{26, `package "orphan" needs consumers`},
	}

	if len(report.Problems) != len(want) {
		t.Fatalf("got %d problems, want %d: %+v", len(report.Problems), len(want), report.Problems)
	}

	for i, w := range want {
		if p := report.Problems[i]; p.Line != w.line || !strings.Contains(p.Message, w.msg) {
			t.Errorf("problem %d: got line %d %q, want line %d %q", i, p.Line, p.Message, w.line, w.msg)
		}
	}
}
