package native

import (
	"context"
	"fmt"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v4/process"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// statsWindow is how long Stats watches CPU time to compute a percentage.
	statsWindow = time.Second
	percent     = 100
)

// Stats implements [contract.Stater]: each unit is its whole process group, so a dev server's watcher and the
// workers it forks count too. CPU is measured over one second.
func (Engine) Stats(ctx context.Context, _ string, handles []contract.Handle) (map[int]contract.Stats, error) {
	groups := map[int]int{} // pgid → handle index
	for i, h := range handles {
		if pid, ok := matches(ctx, h); ok {
			groups[pid] = i
		}
	}

	out := map[int]contract.Stats{}
	if len(groups) == 0 {
		return out, nil
	}

	before, err := sample(ctx, groups)
	if err != nil {
		return out, err
	}

	start := time.Now()

	select {
	case <-ctx.Done():
		return out, fmt.Errorf("measure processes: %w", ctx.Err())
	case <-time.After(statsWindow):
	}

	after, err := sample(ctx, groups)
	if err != nil {
		return out, err
	}

	elapsed := time.Since(start).Seconds()

	for pgid, i := range groups {
		var st contract.Stats

		for pid, t := range after[pgid] {
			// A process started during the window spent all its CPU time in it.
			st.CPU += t.cpu - before[pgid][pid].cpu
			st.Memory += t.rss
		}

		st.CPU = max(0, st.CPU/elapsed*percent)

		out[i] = st
	}

	return out, nil
}

// procSample is one process's CPU seconds so far and resident memory.
type procSample struct {
	cpu float64
	rss uint64
}

// sample reads every process of the given process groups, by group and PID.
func sample(ctx context.Context, groups map[int]int) (map[int]map[int32]procSample, error) {
	pids, err := process.PidsWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}

	out := map[int]map[int32]procSample{}

	for _, pid := range pids {
		pgid, pgErr := syscall.Getpgid(int(pid))
		if _, ours := groups[pgid]; pgErr != nil || !ours {
			continue
		}

		p, newErr := process.NewProcessWithContext(ctx, pid)
		if newErr != nil {
			continue
		}

		times, timesErr := p.TimesWithContext(ctx)
		info, memErr := p.MemoryInfoWithContext(ctx)

		if timesErr != nil || memErr != nil {
			continue
		}

		if out[pgid] == nil {
			out[pgid] = map[int32]procSample{}
		}

		out[pgid][pid] = procSample{cpu: times.User + times.System, rss: info.RSS}
	}

	return out, nil
}

// Capacity implements [contract.Stater]: processes share the host's CPUs and memory, which HostUsage reports.
func (Engine) Capacity(context.Context, string) (contract.Capacity, error) {
	return contract.Capacity{}, nil
}
