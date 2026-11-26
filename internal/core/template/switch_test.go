package template_test

import (
	"testing"

	"github.com/sanlilab/localspace/internal/core/template"
)

// A dependency change must rebuild the image even when the service says not to restart on a switch, or the
// container keeps running with the old dependencies; any other change restarts by default.
func TestSwitchActionRebuildsOnDependencyChanges(t *testing.T) {
	t.Parallel()

	keep := template.Service{OnSwitch: "none", RebuildOn: []string{"package.json"}}
	if got := keep.SwitchAction([]string{"package.json"}); got != "rebuild" {
		t.Errorf("package.json changed: got %s, want rebuild", got)
	}

	if got := (template.Service{}).SwitchAction([]string{"src/a.go"}); got != "restart" {
		t.Errorf("src/a.go changed: got %s, want restart", got)
	}
}
