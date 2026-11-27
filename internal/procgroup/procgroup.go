// Package procgroup measures what whole process groups use. An engine that starts a command in its own group counts
// its children too: a dev server's work runs in node under `pnpm run dev`, not in the shell that started it.
package procgroup

import (
	"context"
	"fmt"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

const (
	// window is how long Measure watches CPU time to compute a percentage.
	window  = time.Second
	percent = 100
)

// Usage is what one process group uses: CPU in percent of one core, resident memory in bytes.
type Usage struct {
	CPU    float64
	Memory uint64
}

// Measure samples the process groups pgids over one second, keyed by group; a group with no process left is absent.
func Measure(ctx context.Context, pgids []int) (map[int]Usage, error) {
	out := map[int]Usage{}
	if len(pgids) == 0 {
		return out, nil
	}

	groups := map[int]bool{}
	for _, g := range pgids {
		groups[g] = true
	}

	before, err := sample(ctx, groups)
	if err != nil {
		return out, err
	}

	start := time.Now()

	select {
	case <-ctx.Done():
		return out, fmt.Errorf("measure processes: %w", ctx.Err())
	case <-time.After(window):
	}

	after, err := sample(ctx, groups)
	if err != nil {
		return out, err
	}

	elapsed := time.Since(start).Seconds()

	for pgid, procs := range after {
		var u Usage

		for pid, t := range procs {
			// A process started during the window spent all its CPU time in it.
			u.CPU += t.cpu - before[pgid][pid].cpu
			u.Memory += t.rss
		}

		u.CPU = max(0, u.CPU/elapsed*percent)
		out[pgid] = u
	}

	return out, nil
}

// procSample is one process's CPU seconds so far and resident memory.
type procSample struct {
	cpu float64
	rss uint64
}

// sample reads every process of the given process groups, by group and PID.
func sample(ctx context.Context, groups map[int]bool) (map[int]map[int32]procSample, error) {
	pids, err := process.PidsWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}

	out := map[int]map[int32]procSample{}

	for _, pid := range pids {
		pgid, ok := groupOf(pid)
		if !ok || !groups[pgid] {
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

// Members lists the PIDs of the processes of the process group pgid.
func Members(ctx context.Context, pgid int) ([]int, error) {
	pids, err := process.PidsWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}

	var out []int

	for _, pid := range pids {
		if g, ok := groupOf(pid); ok && g == pgid {
			out = append(out, int(pid))
		}
	}

	return out, nil
}

// groupOf is the process group of pid. PID 0, which macOS lists as kernel_task, is skipped: getpgid(0) is the
// caller's own group.
func groupOf(pid int32) (int, bool) {
	if pid <= 0 {
		return 0, false
	}

	pgid, err := syscall.Getpgid(int(pid))

	return pgid, err == nil
}
