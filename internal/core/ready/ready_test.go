package ready_test

import (
	"net"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/core/ready"
)

// Dev servers that bind "localhost" may listen on ::1 only; readiness must find them there and say so, so that
// references and the proxy dial ::1 instead of failing with a 502.
func TestReadinessFindsAServerListeningOnIPv6Only(t *testing.T) {
	t.Parallel()

	l, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 loopback: %v", err)
	}

	defer l.Close()

	port := l.Addr().(*net.TCPAddr).Port

	loopback, err := ready.Wait(t.Context(), ready.Check{Port: port, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	if loopback != "::1" {
		t.Fatalf("got %q", loopback)
	}
}
