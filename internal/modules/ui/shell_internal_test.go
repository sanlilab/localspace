package ui

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// A command that ends on its own closes the terminal's socket normally with the reason "ended", which the page
// prints; a socket that just drops reads as [disconnected], as if the server or the network had gone.
func TestATerminalWhoseCommandEndsClosesWithEnded(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}

		defer func() { _ = conn.CloseNow() }()

		runOnSocket(r.Context(), conn, func(ctx context.Context) *exec.Cmd {
			return exec.CommandContext(ctx, "sh", "-c", "echo bye")
		})
	}))
	t.Cleanup(srv.Close)

	conn, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.CloseNow() }()

	for {
		if _, _, err = conn.Read(t.Context()); err != nil {
			break
		}
	}

	var closed websocket.CloseError
	if !errors.As(err, &closed) || closed.Code != websocket.StatusNormalClosure || closed.Reason != "ended" {
		t.Fatalf("the socket ended with %v, want a normal closure with the reason ended", err)
	}
}

// A page that goes ends the command it ran, rather than leaving it running on the server.
func TestATerminalWhosePageGoesEndsItsCommand(t *testing.T) {
	t.Parallel()

	ended := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}

		defer func() { _ = conn.CloseNow() }()

		runOnSocket(r.Context(), conn, func(ctx context.Context) *exec.Cmd {
			return exec.CommandContext(ctx, "sleep", "30")
		})
		close(ended)
	}))
	t.Cleanup(srv.Close)

	conn, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}

	_ = conn.Close(websocket.StatusGoingAway, "")

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the command still runs 5 seconds after its page went")
	}
}
