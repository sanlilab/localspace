package template_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sanlilab/localspace/internal/core/template"
)

// A template that says nothing about https must follow the machine's default, while one that says https: false must
// stay plain even when the machine defaults to HTTPS; reading "unset" as false would ignore the machine setting.
func TestTemplateSchemeBeatsMachineSchemeOnlyWhenWritten(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, yaml       string
		machine, wantTLS bool
	}{
		{"unset follows machine https", "services: {}\n", true, true},
		{"unset follows machine http", "services: {}\n", false, false},
		{"https false beats machine https", "https: false\nservices: {}\n", true, false},
		{"https true beats machine http", "https: true\nservices: {}\n", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, template.FileName), []byte(tc.yaml), 0o600); err != nil {
				t.Fatal(err)
			}

			tpl, _, err := template.Load(dir, filepath.Join(dir, template.FileName), template.TemplateMode, builtins())
			if err != nil {
				t.Fatal(err)
			}

			if got := tpl.TLS(tc.machine); got != tc.wantTLS {
				t.Fatalf("TLS(%t) = %t, want %t", tc.machine, got, tc.wantTLS)
			}
		})
	}
}
