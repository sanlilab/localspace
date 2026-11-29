// Package procgroup starts, measures and stops a command with everything it started. The command is named by its
// PID, which leads its group: pgid.
//
// On Unix the command leads a process group of its own, but its processes can leave it: pnpm runs a package script
// in a group of its own, so `next dev` is no member of the group `pnpm run dev` leads. What a command started is
// therefore its group, every process that descends from a member, and the groups those descendants lead.
//
// On Windows the command runs in a job object, which every process it starts joins. The job is named after the
// command's PID, and the command holds a handle to it: Windows forgets the name of an object nothing holds, and
// with it the way to the job.
package procgroup

import (
	"context"
	"fmt"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

const (
	// window is how long Measure watches CPU time to compute a percentage.
	window  = time.Second
	percent = 100
)

// Usage is what one command uses: CPU in percent of one core, resident memory in bytes.
type Usage struct {
	CPU    float64
	Memory uint64
}

// Measure samples the commands leading the groups pgids over one second, keyed by group; a command with no process
// left is absent.
func Measure(ctx context.Context, pgids []int) (map[int]Usage, error) {
	out := map[int]Usage{}
	if len(pgids) == 0 {
		return out, nil
	}

	before, err := sample(ctx, pgids)
	if err != nil {
		return out, err
	}

	start := time.Now()

	select {
	case <-ctx.Done():
		return out, fmt.Errorf("measure processes: %w", ctx.Err())
	case <-time.After(window):
	}

	after, err := sample(ctx, pgids)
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

// Members lists the PIDs of the command leading group pgid.
func Members(ctx context.Context, pgid int) ([]int, error) {
	commands, err := processes(ctx, []int{pgid})
	if err != nil {
		return nil, err
	}

	pids := commands[pgid]
	out := make([]int, len(pids))

	for i, pid := range pids {
		out[i] = int(pid)
	}

	return out, nil
}

// procSample is one process's CPU seconds so far and resident memory.
type procSample struct {
	cpu float64
	rss uint64
}

// sample reads every process of the commands leading the given groups, by group and PID.
func sample(ctx context.Context, pgids []int) (map[int]map[int32]procSample, error) {
	commands, err := processes(ctx, pgids)
	if err != nil {
		return nil, err
	}

	out := map[int]map[int32]procSample{}

	for pgid, pids := range commands {
		for _, pid := range pids {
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
	}

	return out, nil
}
