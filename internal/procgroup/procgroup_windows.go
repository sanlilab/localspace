package procgroup

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The job access rights x/sys/windows does not define.
const (
	jobQuery     = 0x0004 // JOB_OBJECT_QUERY
	jobTerminate = 0x0008 // JOB_OBJECT_TERMINATE
)

// maxProcesses is how many processes of one command listJob reads.
const maxProcesses = 4096

// openJobObject is OpenJobObjectW, which x/sys/windows does not wrap.
//
//nolint:gochecknoglobals // found once
var openJobObject = windows.NewLazySystemDLL("kernel32.dll").NewProc("OpenJobObjectW")

// Start starts cmd as the leader of a group of its own: in a job every process it starts joins, with a console of
// its own and no window, so that Ctrl-C in the terminal does not reach it. cmd starts suspended and runs once it is
// in the job, so that nothing it starts escapes the job.
func Start(cmd *exec.Cmd) error {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}

	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW

	if err := cmd.Start(); err != nil {
		return err
	}

	if err := join(cmd); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()

		return fmt.Errorf("put %s in a job: %w", cmd.Path, err)
	}

	return nil
}

// join puts the suspended process of cmd in a new job named after its PID, gives the process a handle to the job,
// which keeps the name while the process runs, and resumes it.
func join(cmd *exec.Cmd) error {
	pid := cmd.Process.Pid

	name, err := windows.UTF16PtrFromString(jobName(pid))
	if err != nil {
		return fmt.Errorf("name the job: %w", err)
	}

	job, err := windows.CreateJobObject(nil, name)
	if err != nil {
		return fmt.Errorf("create the job: %w", err)
	}

	defer func() { _ = windows.CloseHandle(job) }()

	handleErr := cmd.Process.WithHandle(func(h uintptr) {
		proc := windows.Handle(h)

		if err = windows.AssignProcessToJobObject(job, proc); err != nil {
			err = fmt.Errorf("assign the process: %w", err)

			return
		}

		var held windows.Handle

		self := windows.CurrentProcess()
		if err = windows.DuplicateHandle(self, job, proc, &held, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
			err = fmt.Errorf("give the process the job: %w", err)
		}
	})
	if handleErr != nil {
		return fmt.Errorf("reach the process: %w", handleErr)
	}

	if err != nil {
		return err
	}

	return resume(pid)
}

// resume resumes the threads of process pid, which CREATE_SUSPENDED started with its main thread suspended.
func resume(pid int) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return fmt.Errorf("list threads: %w", err)
	}

	defer func() { _ = windows.CloseHandle(snap) }()

	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}

	for err = windows.Thread32First(snap, &entry); err == nil; err = windows.Thread32Next(snap, &entry) {
		if int(entry.OwnerProcessID) != pid {
			continue
		}

		thread, openErr := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if openErr != nil {
			return fmt.Errorf("open thread %d: %w", entry.ThreadID, openErr)
		}

		_, resumeErr := windows.ResumeThread(thread)
		_ = windows.CloseHandle(thread)

		if resumeErr != nil {
			return fmt.Errorf("resume thread %d: %w", entry.ThreadID, resumeErr)
		}
	}

	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return fmt.Errorf("list threads: %w", err)
	}

	return nil
}

// Leads reports whether pid leads a group, as a command [Start] started does while it runs: its job is reachable.
func Leads(pid int) bool {
	job, err := openJob(pid, jobQuery)
	if err != nil {
		return false
	}

	_ = windows.CloseHandle(job)

	return true
}

// Stop ends the command leading group pgid and every process in its job. Windows has no SIGTERM, so they are
// terminated at once; Stop then waits up to wait for them to be gone. self must be 0: a process in the job cannot
// end it and go on.
func Stop(ctx context.Context, pgid, self int, wait, poll time.Duration) error {
	if self != 0 {
		return errors.New("stop process group: sparing a process is not supported on Windows")
	}

	job, err := openJob(pgid, jobQuery|jobTerminate)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("open the job of %d: %w", pgid, err)
	}

	defer func() { _ = windows.CloseHandle(job) }()

	if err = windows.TerminateJobObject(job, 1); err != nil {
		return fmt.Errorf("stop the job of %d: %w", pgid, err)
	}

	for deadline := time.Now().Add(wait); ; {
		left, listErr := listJob(job)
		if listErr != nil {
			return listErr
		}

		if len(left) == 0 {
			return nil
		}

		if !time.Now().Before(deadline) {
			return fmt.Errorf("stop the job of %d: %d processes still run after %s", pgid, len(left), wait)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("stop the job of %d: %w", pgid, ctx.Err())
		case <-time.After(poll):
		}
	}
}

// processes lists the processes of the commands leading the groups pgids, by group; a command with no process left
// is absent.
func processes(_ context.Context, pgids []int) (map[int][]int32, error) {
	out := make(map[int][]int32, len(pgids))

	for _, pgid := range pgids {
		job, err := openJob(pgid, jobQuery)
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("open the job of %d: %w", pgid, err)
		}

		pids, err := listJob(job)
		_ = windows.CloseHandle(job)

		if err != nil {
			return nil, err
		}

		if len(pids) > 0 {
			out[pgid] = pids
		}
	}

	return out, nil
}

// jobName is the name of the job of the command pid leads, in the session's namespace.
func jobName(pid int) string {
	return `Local\localspace-` + strconv.Itoa(pid)
}

// openJob opens the job of the command pid leads; the error is ERROR_FILE_NOT_FOUND when that command no longer
// runs.
func openJob(pid int, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(jobName(pid))
	if err != nil {
		return 0, fmt.Errorf("name the job: %w", err)
	}

	h, _, err := openJobObject.Call(uintptr(access), 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return 0, err
	}

	return windows.Handle(h), nil
}

// processIDList is JOBOBJECT_BASIC_PROCESS_ID_LIST with room for maxProcesses PIDs.
type processIDList struct {
	_      uint32 // NumberOfAssignedProcesses
	listed uint32
	ids    [maxProcesses]uintptr
}

// listJob lists the PIDs of the processes in job.
func listJob(job windows.Handle) ([]int32, error) {
	list := new(processIDList)

	err := windows.QueryInformationJobObject(
		job,
		windows.JobObjectBasicProcessIdList,
		uintptr(unsafe.Pointer(list)),
		uint32(unsafe.Sizeof(*list)),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("list the processes of a job: %w", err)
	}

	out := make([]int32, list.listed)

	for i := range out {
		out[i] = int32(list.ids[i]) //nolint:gosec // G115: PIDs fit in int32.
	}

	return out, nil
}
