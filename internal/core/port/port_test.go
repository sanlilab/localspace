package port_test

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/port"
	"github.com/sanlilab/localspace/internal/core/state"
)

// Parallel agents run `lo up` at once, each in its own process with its own connection to the state database; two
// of them must never get the same port.
func TestParallelAllocationsGetDistinctPorts(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "localspace.db")

	stores := make([]*state.Store, 2)
	for i := range stores {
		s, err := state.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = s.Shutdown(t.Context()) })
		stores[i] = s
	}

	const workers = 20

	ports := make([]int, workers)
	errs := make([]error, workers)

	var wg sync.WaitGroup
	for n := range workers {
		wg.Go(func() {
			ports[n], errs[n] = port.Allocate(t.Context(), stores[n%2], fmt.Sprintf("ws%d", n), "web", 20000, 29999)
		})
	}

	wg.Wait()

	seen := map[int]bool{}

	for n, p := range ports {
		if errs[n] != nil {
			t.Fatal(errs[n])
		}

		if seen[p] {
			t.Fatalf("port %d allocated twice: %v", p, ports)
		}

		seen[p] = true
	}
}

func openStore(t *testing.T) *state.Store {
	t.Helper()

	s, err := state.Open(t.Context(), filepath.Join(t.TempDir(), "localspace.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = s.Shutdown(t.Context()) })

	return s
}

// listen takes a free loopback port, as a foreign process would, and returns it with its release.
func listen(t *testing.T) (int, func()) {
	t.Helper()

	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("not a TCP address: %v", l.Addr())
	}

	return addr.Port, func() { _ = l.Close() }
}

// freePort is a port nothing listens on right now.
func freePort(t *testing.T) int {
	t.Helper()

	p, release := listen(t)
	release()

	return p
}

// The proxy asks for its configured port first, takes one from the range when a foreign process holds it, keeps that
// choice while the proxy runs, and gives it up for a free port only when something else took it: public URLs must
// not jump between runs.
func TestReserveFallsBackToTheRangeAndStays(t *testing.T) {
	t.Parallel()

	store, fallback := openStore(t), freePort(t)

	preferred, release := listen(t)
	defer release()

	w := port.Want{Owner: "proxy", Name: "http", Prefer: preferred, Recheck: true}

	got, err := port.Reserve(t.Context(), store, w, fallback, fallback)
	if err != nil || got != fallback {
		t.Fatalf("preferred port %d is busy, want the range's %d: got %d, %v", preferred, fallback, got, err)
	}

	// The preferred port frees up, yet the recorded one stays.
	release()

	if got, err = port.Reserve(t.Context(), store, w, fallback, fallback); err != nil || got != fallback {
		t.Fatalf("a recorded port moved: got %d, %v", got, err)
	}

	// While the proxy runs (Recheck off) its own port looks busy and must stay recorded.
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(fallback)))
	if err != nil {
		t.Skipf("the recorded port was taken meanwhile: %v", err)
	}

	defer func() { _ = l.Close() }()

	w.Recheck = false

	if got, err = port.Reserve(t.Context(), store, w, fallback, fallback); err != nil || got != fallback {
		t.Fatalf("a running proxy lost its port: got %d, %v", got, err)
	}
}

// Nothing free in the range fails with a clear error naming the range.
func TestReserveFailsNamingTheRange(t *testing.T) {
	t.Parallel()

	busy, release := listen(t)
	defer release()

	_, err := port.Reserve(t.Context(), openStore(t), port.Want{Owner: "proxy", Name: "http", Prefer: busy}, busy, busy)

	var coded *contract.Error
	if !errors.As(err, &coded) || coded.Code != contract.Unavailable ||
		!strings.Contains(err.Error(), fmt.Sprintf("%d-%d", busy, busy)) {
		t.Fatalf("want unavailable naming %d-%d, got %v", busy, busy, err)
	}
}

// A dev server of another localspace home, or any program, that listens on the wildcard address holds the port too:
// given to a service, the service fails to bind while readiness reaches the other program and reports it ready.
func TestAPortHeldOnTheWildcardAddressIsNotFree(t *testing.T) {
	t.Parallel()

	for _, network := range []string{"tcp4", "tcp6"} {
		l, err := (&net.ListenConfig{}).Listen(t.Context(), network, ":0")
		if err != nil {
			t.Logf("%s: %v", network, err)

			continue
		}

		addr, ok := l.Addr().(*net.TCPAddr)
		if !ok {
			t.Fatalf("not a TCP address: %v", l.Addr())
		}

		if port.Free(t.Context(), addr.Port) {
			t.Errorf("%s: port %d is held on the wildcard address, yet reported free", network, addr.Port)
		}

		_ = l.Close()
	}
}
