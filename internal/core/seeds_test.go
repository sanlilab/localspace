package core_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

// payment reads the files that a command in orders fills. Without orders they stay empty, which a person must hear.
func TestAStartTellsOfASeedThatNobodyRuns(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, map[string]string{
		"backend": "resources: {files: {kind: volume, seed: {run: \"true\", service: orders}}}\n",
		"payment": `, env: {FILES: "${files.name}"}`,
		"orders":  `, env: {FILES: "${files.name}"}`,
	})
	want := "files is not seeded, as orders runs its seed; lo up shop-a --service orders adds orders"

	for services, warnings := range map[string][]string{"payment": {want}, "payment orders": nil, "booking": nil} {
		mustNewIn(t, c, contract.NewRequest{Name: "shop-a", Template: "backend", Services: strings.Fields(services)})

		res, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"})
		if err != nil || !slices.Equal(res.Warnings, warnings) {
			t.Errorf("up with %s warns %q (%v), want %q", services, res.Warnings, err, warnings)
		}

		if _, err = c.Remove(t.Context(), "shop-a", true); err != nil {
			t.Fatal(err)
		}
	}
}

// Later the template fills the files from orders, which the workspace does not have. They keep what payment put there.
func TestAStartSaysNothingOfASeedThatRanBefore(t *testing.T) {
	t.Parallel()

	files := `, env: {FILES: "${files.name}"}`
	c, _, _ := checkoutCore(t, nil, map[string]string{
		"backend": "resources: {files: {kind: volume, seed: {run: \"true\", service: payment}}}\n",
		"payment": files,
		"orders":  files,
	})
	mustNewIn(t, c, contract.NewRequest{Name: "shop-a", Template: "backend", Services: []string{"payment"}})

	all, err := c.Templates(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(all[0].Dir, "localspace.yaml")

	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	for _, by := range []string{"payment", "orders"} {
		seed := strings.Replace(string(text), "service: payment}}", "service: "+by+"}}", 1)
		if err = os.WriteFile(path, []byte(seed), 0o600); err != nil {
			t.Fatal(err)
		}

		res, upErr := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"})
		if upErr != nil || len(res.Warnings) > 0 {
			t.Errorf("up with a seed by %s warns %q (%v)", by, res.Warnings, upErr)
		}
	}
}
