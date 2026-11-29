//go:build integration

package docker_test

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/engine/docker"
)

// A container someone else created under a name localspace used (a user's `docker run --name ...` after a crash)
// must survive `lo rm`, which holds only the old container's handle, and `lo up` must refuse rather than replace it.
func TestAContainerLocalspaceDidNotStartIsLeftUntouched(t *testing.T) {
	t.Parallel()

	e := docker.New()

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

// An agent gives up on a command through lo mcp by cancelling the call. Killing docker exec leaves the command
// running inside the container (moby/moby#9098), so the engine must end it there, with what it started.
func TestCancelledExecEndsWhatTheCommandStartedInTheContainer(t *testing.T) {
	t.Parallel()

	e := docker.New()

	endpoint, err := e.Endpoint(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	u := contract.Unit{Owner: "test0002", Name: "web", Endpoint: endpoint, Image: "busybox:1", Command: "sleep 600"}

	t.Cleanup(func() { _ = e.RemoveOwner(context.WithoutCancel(t.Context()), endpoint, u.Owner) })

	h, err := e.Start(t.Context(), u)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = e.Remove(context.WithoutCancel(t.Context()), u, h) })

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() {
		_, execErr := e.Exec(ctx, u, h, []string{"sh", "-c", "sleep 301 & sleep 302"},
			contract.Stdio{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard})
		done <- execErr
	}()

	running := func() bool {
		out, _ := exec.CommandContext(context.WithoutCancel(t.Context()), "docker", "top", h["id"]).Output()

		return strings.Contains(string(out), "sleep 301") || strings.Contains(string(out), "sleep 302")
	}

	for deadline := time.Now().Add(15 * time.Second); !running(); {
		if time.Now().After(deadline) {
			t.Fatal("the command did not start")
		}

		time.Sleep(100 * time.Millisecond)
	}

	cancel()

	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("a cancelled exec did not return")
	}

	if running() {
		t.Fatal("the command kept running in the container after its cancel")
	}
}
