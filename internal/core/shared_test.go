package core_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// Sharing a service that depends on something a workspace owns breaks every workspace using it, and only the
// template's author knows; --share must refuse what the template does not mark shareable.
func TestShareRefusesAServiceTheTemplateDoesNotMarkShareable(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	customer := newRepo(t, root, "customer-service")
	c := newCore(t, withProcessEngine(), "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {customer-service: %s}
services:
  customer: {repo: customer-service, run: process, command: "true"}
`, customer))

	_, err = c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping", Share: []string{"customer"}})

	if e, ok := errors.AsType[*contract.Error](err); !ok || e.Code != contract.Invalid {
		t.Fatalf("got %v, want an invalid --share", err)
	}
}
