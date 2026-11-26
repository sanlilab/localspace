//go:build integration

package docker_test

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/engine/docker"
)

// A container someone else created under a name localspace used (a user's `docker run --name ...` after a crash)
// must survive `lo rm`, which holds only the old container's handle, and `lo up` must refuse rather than replace it.
func TestAContainerLocalspaceDidNotStartIsLeftUntouched(t *testing.T) {
	t.Parallel()

	var e docker.Engine

	endpoint, err := e.Endpoint(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	u := contract.Unit{Owner: "test0001", Name: "web", Endpoint: endpoint, Image: "busybox:1", Command: "sleep 600"}
	name := "ls-" + u.Owner + "-" + u.Name

	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", name).Run()
		_ = e.RemoveOwner(context.WithoutCancel(t.Context()), endpoint, u.Owner)
	})

	h, err := e.Start(t.Context(), u)
	if err != nil {
		t.Fatal(err)
	}

	if out, rmErr := exec.CommandContext(t.Context(), "docker", "rm", "-f", h["id"]).CombinedOutput(); rmErr != nil {
		t.Fatalf("%v: %s", rmErr, out)
	}

	if out, runErr := exec.CommandContext(t.Context(), "docker", "run", "-d", "--name", name, "busybox:1",
		"sleep", "600").CombinedOutput(); runErr != nil {
		t.Fatalf("%v: %s", runErr, out)
	}

	if err = e.Remove(t.Context(), u, h); err != nil {
		t.Fatalf("remove with the old handle: %v", err)
	}

	_, err = e.Start(t.Context(), u)

	var ce *contract.Error
	if !errors.As(err, &ce) || ce.Code != contract.Conflict {
		t.Fatalf("start over the foreign container: got %v", err)
	}

	if out, inspectErr := exec.CommandContext(t.Context(), "docker", "inspect", name).
		CombinedOutput(); inspectErr != nil {
		t.Fatalf("the foreign container was removed: %s", out)
	}
}
