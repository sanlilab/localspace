package core_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

// A plugin's engine or resource kind is removed only when nothing uses it: a workspace keeps the engine it was
// created with and the provider that created its resources, so both must name it, before it has ever started.
func TestProviderUsersNameTheWorkspacesThatNeedAProvider(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	app := newRepo(t, root, "app")

	i := withProcessEngine()
	do.ProvideNamedValue[contract.Engine](i, contract.DockerEngineService, containerEngine{})
	do.ProvideNamedValue[contract.Resource](i, "resource.volume", emptyResource{})

	c := newCore(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true", env: {FILES: "${files.name}"}}
resources:
  files: {kind: volume}
`, app))

	if _, err = c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	users, err := c.ProviderUsers(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, provider := range []string{"engine.native", "resource.volume"} {
		if !slices.Equal(users[provider], []string{"shop-a"}) {
			t.Errorf("%s is used by %v, want [shop-a]; all: %v", provider, users[provider], users)
		}
	}
}
