package core_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

// dualResource offers both isolations, as postgres does.
type dualResource struct{ emptyResource }

func (dualResource) Isolations() []contract.Isolation {
	return []contract.Isolation{contract.Instance, contract.Database}
}

// A resource that runs its own image, such as postgres with pgvector, gets its own instance: a shared database
// server runs the official image, which lacks the extension, so asking for database isolation is refused.
func TestAResourceWithAnImageRunsItsOwnInstance(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	i := withProcessEngine()
	do.ProvideNamedValue[contract.Engine](i, contract.DockerEngineService, containerEngine{})
	do.ProvideNamedValue[contract.Resource](i, "resource.postgres", dualResource{})

	c := newCore(t, i, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true", env: {DB: "${db.name}"}}
resources:
  db: {kind: postgres, image: "pgvector/pgvector:pg16"}
`, newRepo(t, root, "app")))

	_, err = c.New(t.Context(), contract.NewRequest{
		Name: "shop-a", Template: "shop", Isolation: map[string]contract.Isolation{"db": contract.Database},
	})

	if e, ok := errors.AsType[*contract.Error](err); !ok || e.Code != contract.Invalid {
		t.Fatalf("database isolation for a resource with an image: %v, want invalid", err)
	}

	ws, err := c.New(t.Context(), contract.NewRequest{Name: "shop-b", Template: "shop"})
	if err != nil {
		t.Fatal(err)
	}

	if r := ws.Resources[0]; r.Isolation != contract.Instance || r.Image != "pgvector/pgvector:pg16" {
		t.Fatalf("db is %s with image %q, want its own instance of pgvector", r.Isolation, r.Image)
	}
}
