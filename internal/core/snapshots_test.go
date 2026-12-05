package core_test

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

// savedResource is a resource kind that keeps its data in memory and can save and restore it.
type savedResource struct {
	emptyResource

	data map[string]string
}

func (s savedResource) Snapshot(
	_ context.Context, r contract.ResourceSpec, _ contract.Provision, _ map[string]string, w io.Writer,
) error {
	_, err := io.WriteString(w, s.data[r.Name])

	return err
}

func (s savedResource) Restore(
	_ context.Context, r contract.ResourceSpec, _ contract.Provision, _ map[string]string, in io.Reader,
) error {
	data, err := io.ReadAll(in)
	s.data[r.Name] = string(data)

	return err
}

// A snapshot that dropped a resource it cannot save without a word would let a restore look complete while it left
// that resource's data as it was; the skipped one is named, with its reason, in the snapshot and in the restore.
func TestSnapshotRestoresWhatItSavedAndNamesWhatItSkipped(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	app := newRepo(t, root, "app")
	files := savedResource{data: map[string]string{"files": "v1"}}

	i := withProcessEngine()
	do.ProvideNamedValue[contract.Engine](i, contract.DockerEngineService, containerEngine{})
	do.ProvideNamedValue[contract.Resource](i, "resource.volume", files)
	do.ProvideNamedValue[contract.Resource](i, "resource.redis", emptyResource{})

	c := newCore(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true", env: {FILES: "${files.name}", CACHE: "${cache.name}"}}
resources:
  files: {kind: volume}
  cache: {kind: redis}
`, app))

	if _, err = c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	if _, err = c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	snap, err := c.Snapshot(t.Context(), contract.SnapshotRequest{Workspace: "shop-a", Name: "before"})
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]contract.SnapshotResource{}
	for _, r := range snap.Resources {
		byName[r.Name] = r
	}

	if got := byName["files"]; got.Skipped != "" || got.Bytes != 2 {
		t.Errorf("files = %+v, want saved with 2 bytes", got)
	}

	if got := byName["cache"]; !strings.Contains(got.Skipped, "cannot be snapshotted") {
		t.Errorf("cache = %+v, want skipped because its kind cannot be snapshotted", got)
	}

	files.data["files"] = "v2"

	restored, err := c.Restore(t.Context(), contract.RestoreRequest{Workspace: "shop-a", Name: "before"})
	if err != nil {
		t.Fatal(err)
	}

	if files.data["files"] != "v1" {
		t.Errorf("files hold %q after the restore, want v1", files.data["files"])
	}

	if len(restored.Resources) != 2 || restored.Resources[1].Skipped == "" {
		t.Errorf("restore reported %+v, want files restored and cache skipped", restored.Resources)
	}

	listed, err := c.Snapshots(t.Context(), "shop-a")
	if err != nil || len(listed) != 1 || listed[0].Name != "before" {
		t.Errorf("snapshots = %+v, %v; want the one called before", listed, err)
	}
}
