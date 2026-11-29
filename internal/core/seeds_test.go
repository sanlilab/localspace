package core_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

// containerEngine stands in for engine.docker where a test starts nothing.
type containerEngine struct{ processEngine }

func (containerEngine) Runs() []contract.RunKind { return []contract.RunKind{contract.RunContainer} }

// emptyResource stands in for resource.volume: nothing to run, nothing to provide.
type emptyResource struct{}

func (emptyResource) Isolations() []contract.Isolation {
	return []contract.Isolation{contract.Instance}
}
func (emptyResource) DefaultPort() int { return 0 }

func (emptyResource) Instance(contract.ResourceSpec, string) (*contract.Unit, error) {
	return nil, nil //nolint:nilnil // no unit is the answer for a volume
}

func (emptyResource) SharedServer(int) (*contract.Unit, error) {
	return nil, nil //nolint:nilnil // no server is the answer for a volume
}

func (emptyResource) Provide(context.Context, contract.ResourceSpec, contract.Provision) (map[string]string, error) {
	return map[string]string{}, nil
}

func (emptyResource) Attributes() []string { return []string{"name"} }

func (emptyResource) References(r contract.ResourceSpec, _ map[string]string, _ contract.Address) map[string]string {
	return map[string]string{"name": r.Name}
}

func (emptyResource) Drop(context.Context, contract.ResourceSpec, contract.Provision, map[string]string) error {
	return nil
}

// A seed command that ran on every up would wipe or duplicate a developer's data each time (php artisan db:seed
// is not idempotent); it must run once, and again only after lo db reset.
func TestSeedCommandRunsOnceAndAgainAfterAReset(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	app := newRepo(t, root, "app")
	log := filepath.Join(root, "seed.log")

	i := withProcessEngine()
	do.ProvideNamedValue[contract.Engine](i, contract.DockerEngineService, containerEngine{})
	do.ProvideNamedValue[contract.Resource](i, "resource.volume", emptyResource{})

	c := newCore(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true", env: {FILES: "${files.name}"}}
resources:
  files: {kind: volume, seed: {run: "echo seeded >> %s", service: app}}
`, app, log))

	if _, err = c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	seeds := func() int {
		data, _ := os.ReadFile(log)

		return strings.Count(string(data), "seeded")
	}

	for range 2 {
		if _, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
			t.Fatal(err)
		}
	}

	if n := seeds(); n != 1 {
		t.Fatalf("seeded %d times over two ups, want once", n)
	}

	if _, err = c.DBReset(t.Context(), "shop-a", "files"); err != nil {
		t.Fatal(err)
	}

	if n := seeds(); n != 2 {
		t.Fatalf("seeded %d times after a reset, want twice", n)
	}
}
