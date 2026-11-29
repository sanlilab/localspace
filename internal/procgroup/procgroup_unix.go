//go:build unix

package procgroup

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

// Start starts cmd as the leader of a process group of its own, out of the terminal's: Ctrl-C there does not reach
// it.
func Start(cmd *exec.Cmd) error {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}

	cmd.SysProcAttr.Setpgid = true

	return cmd.Start()
}

// Leads reports whether pid leads a group, as a command [Start] started does while it runs. PID 0 leads none:
// getpgid(0) is the caller's own group.
func Leads(pid int) bool {
	if pid <= 0 {
		return false
	}

	pgid, err := syscall.Getpgid(pid)

	return err == nil && pgid == pid
}

// Stop ends the command leading process group pgid: SIGTERM to its group and to each group its processes lead,
// SIGKILL to every one of them still there after wait. self, when not 0, is spared: a process ending the group it
// is in. The groups are read once, before the signals: a process whose parent the SIGTERM ends is reparented to
// init, and its descent is lost.
func Stop(ctx context.Context, pgid, self int, wait, poll time.Duration) error {
	t, err := snapshot(ctx)
	if err != nil {
		return err
	}

	groups := map[int]bool{pgid: true}

	for _, pid := range t.command(pgid) {
		// Only groups the command's processes lead: one it joined could hold anything, lo itself included.
		if g := t.group[pid]; g == int(pid) {
			groups[g] = true
		}
	}

	for g := range groups {
		if err = syscall.Kill(-g, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("stop process group %d: %w", g, err)
		}
	}

	for deadline := time.Now().Add(wait); time.Now().Before(deadline); {
		left, membersErr := members(ctx, groups, self)
		if membersErr != nil {
			return membersErr
		}

		if len(left) == 0 {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("stop process group %d: %w", pgid, ctx.Err())
		case <-time.After(poll):
		}
	}

	left, err := members(ctx, groups, self)
	if err != nil {
		return err
	}

	for _, pid := range left {
		if err = syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("kill %d: %w", pid, err)
		}
	}

	return nil
}

// processes lists the processes of the commands leading the groups pgids, by group; a command with no process left
// is absent.
func processes(ctx context.Context, pgids []int) (map[int][]int32, error) {
	t, err := snapshot(ctx)
	if err != nil {
		return nil, err
	}

	out := make(map[int][]int32, len(pgids))

	for _, pgid := range pgids {
		if pids := t.command(pgid); len(pids) > 0 {
			out[pgid] = pids
		}
	}

	return out, nil
}

// table is every process's group and children, read at one moment.
type table struct {
	group    map[int32]int
	children map[int32][]int32
}

// snapshot reads the process table.
func snapshot(ctx context.Context) (table, error) {
	pids, err := process.PidsWithContext(ctx)
	if err != nil {
		return table{}, fmt.Errorf("list processes: %w", err)
	}

	t := table{group: make(map[int32]int, len(pids)), children: map[int32][]int32{}}

	for _, pid := range pids {
		pgid, ok := groupOf(pid)
		if !ok {
			continue
		}

		t.group[pid] = pgid

		p, newErr := process.NewProcessWithContext(ctx, pid)
		if newErr != nil {
			continue
		}

		if ppid, ppidErr := p.PpidWithContext(ctx); ppidErr == nil {
			t.children[ppid] = append(t.children[ppid], pid)
		}
	}

	return t, nil
}

// command lists the processes of the command leading group pgid: the group's members, their descendants, and the
// members of each group a descendant leads.
func (t table) command(pgid int) []int32 {
	seen := map[int32]bool{}
	groups := map[int]bool{pgid: true}

	var (
		out   []int32
		queue []int32
	)

	add := func(pid int32) {
		if !seen[pid] {
			seen[pid] = true
			out = append(out, pid)
			queue = append(queue, pid)
		}
	}

	addGroup := func(g int) {
		groups[g] = true

		for pid, pg := range t.group {
			if pg == g {
				add(pid)
			}
		}
	}

	addGroup(pgid)

	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]

		for _, child := range t.children[pid] {
			add(child)

			if g := t.group[child]; !groups[g] && g == int(child) {
				addGroup(g)
			}
		}
	}

	return out
}

// members lists the processes of groups, but self.
func members(ctx context.Context, groups map[int]bool, self int) ([]int, error) {
	pids, err := process.PidsWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}

	var out []int

	for _, pid := range pids {
		if g, ok := groupOf(pid); ok && groups[g] && int(pid) != self {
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
