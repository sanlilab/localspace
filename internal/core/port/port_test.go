package port_test

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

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
