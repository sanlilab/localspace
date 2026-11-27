package native

import (
	"context"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/procgroup"
)

// Stats implements [contract.Stater]: each unit is its whole process group, so a dev server's watcher and the
// workers it forks count too. CPU is measured over one second.
func (Engine) Stats(ctx context.Context, _ string, handles []contract.Handle) (map[int]contract.Stats, error) {
	groups := map[int]int{} // pgid → handle index
	pgids := []int{}

	for i, h := range handles {
		if pid, ok := matches(ctx, h); ok {
			groups[pid] = i
			pgids = append(pgids, pid)
		}
	}

	usage, err := procgroup.Measure(ctx, pgids)

	out := map[int]contract.Stats{}
	for pgid, u := range usage {
		out[groups[pgid]] = contract.Stats{CPU: u.CPU, Memory: u.Memory}
	}

	return out, err
}

// Capacity implements [contract.Stater]: processes share the host's CPUs and memory, which HostUsage reports.
func (Engine) Capacity(context.Context, string) (contract.Capacity, error) {
	return contract.Capacity{}, nil
}
