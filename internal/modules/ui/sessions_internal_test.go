package ui

import (
	"context"
	"testing"
)

// The guard reads a session, then registers the request with it, and lo ui sessions rm can run between the two. A
// request registered with a session that is gone was never cancelled: a terminal opened then ran on after the
// sign-out.
func TestARequestOfASessionRevokedBeforeItIsTrackedIsRefused(t *testing.T) {
	t.Parallel()

	s := newSessions("", "", "token", nil)

	secret, err := s.create("127.0.0.1:7090", "test")
	if err != nil {
		t.Fatal(err)
	}

	h, ok := s.use(secret)
	if !ok {
		t.Fatal("a new session is not usable")
	}

	if _, err = s.revoke(""); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	if untrack, tracked := s.track(h, cancel); tracked {
		untrack()
		t.Fatal("a request was tracked for a revoked session")
	}

	if ctx.Err() != nil {
		t.Fatal("a refused request was cancelled instead of refused")
	}
}
