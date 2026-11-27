package template_test

import (
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/core/template"
)

// The spec's example is the documented template format; if it stops validating, the docs and the code disagree.
func TestSpecExampleIsValid(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/shopping")
	if err != nil {
		t.Fatal(err)
	}

	if len(report.Problems) != 0 {
		t.Errorf("problems: %+v", report.Problems)
	}
}

// Typical mistakes must all be reported in one run, each at its line, before anything starts. The misspelt
// "exspose" also leaves booking unexposed, so the frontend's public_url is reported too; an image service has no
// source, so a repo on it is a mistake.
func TestMistakesAreReportedAtTheirLines(t *testing.T) {
	t.Parallel()

	report, err := template.Validate("testdata/broken")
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
		{24, `repo is for services built from a source`},
		{30, `unknown resource kind "mongodb"`},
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
