package template_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/template"
)

// The template has mistakes: a person who looks for a profile must still find it.
func TestProfilesTellTheServicesOfEach(t *testing.T) {
	t.Parallel()

	file := filepath.Join(writeTemplates(t, map[string]string{template.FileName: `resources: {db: {kind: no-such-kind}}
profiles: [demo]
services:
  payment: {profiles: [checkout, demo]}
  booking: {profiles: [returns, checkout, checkout], port: many}
  orders: {}
`}), template.FileName)

	got, err := template.Profiles(file)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]contract.ProfileTemplate{
		"checkout": {Services: []string{"booking", "payment"}},
		"returns":  {Services: []string{"booking"}},
		"demo":     {Services: []string{"booking", "orders", "payment"}, All: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("profiles %v, want %v", got, want)
	}
}

// Read as a template without profiles, it would silently be missing from the workspaces of a profile.
func TestProfilesThatCannotBeReadAreAnError(t *testing.T) {
	t.Parallel()

	for name, src := range map[string]string{
		"a word at the top": "profiles: checkout\nservices:\n  booking: {}\n",
		"a word for a list": "services:\n  booking:\n    profiles: checkout\n",
		"no YAML":           "services:\n  booking: {profiles: [checkout}\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			file := filepath.Join(writeTemplates(t, map[string]string{template.FileName: src}), template.FileName)

			_, err := template.Profiles(file)
			if err == nil || !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "line ") {
				t.Errorf("profiles: %v, want an error with the file and the line", err)
			}
		})
	}
}

func TestTheNameOfAProfileIsChecked(t *testing.T) {
	t.Parallel()

	const service = `    run: process
    command: "true"
    profiles: [checkout, Check Out]
`

	const backend = "repos: {backend: /tmp/backend}\nservices:\n  booking:\n    repo: backend\n"

	for name, tt := range map[string]struct {
		file      string
		mode      template.Mode
		src, want string
	}{
		"at a service": {
			template.FileName, template.TemplateMode, backend + service,
			`7:26: profile "Check Out" must be lowercase letters, digits and dashes`,
		},
		"at the top": {
			template.FileName, template.TemplateMode,
			"profiles: [Check Out]\n" + backend + "    run: process\n    command: \"true\"\n",
			`1:12: profile "Check Out" must be lowercase letters, digits and dashes`,
		},
		"at a service of a repository": {
			template.RepoFileName, template.WorktreeMode, "services:\n  booking:\n" + service,
			"5:15: profiles are not used in .localspace.yaml",
		},
		"at the top of a repository": {
			template.RepoFileName, template.WorktreeMode,
			"profiles: [checkout]\nservices:\n  booking:\n    run: process\n    command: \"true\"\n",
			"1:11: profiles are not used in .localspace.yaml",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := writeTemplates(t, map[string]string{tt.file: tt.src})

			_, report, err := template.Load(dir, filepath.Join(dir, tt.file), tt.mode, builtins())
			if err != nil || len(report.Problems) != 1 {
				t.Fatalf("problems %+v, %v; want one", report.Problems, err)
			}

			if p := report.Problems[0]; !strings.HasPrefix(p.At(tt.file)+": "+p.Message, tt.file+":"+tt.want) {
				t.Errorf("problem %s: %s, want %s", p.At(tt.file), p.Message, tt.want)
			}
		})
	}
}
