//go:build windows

package proc

import (
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// job is a Job Object with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE: the program and
// everything it starts (a child cannot leave a job that does not allow
// breakaway) end when the job is terminated or its last handle is closed.
type job struct {
	mu     sync.Mutex
	handle windows.Handle // 0 once closed
	cmd    *exec.Cmd
}

var ntResumeProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")

func start(cmd *exec.Cmd) (Contained, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("job object: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(h)
		return nil, fmt.Errorf("job object: %w", err)
	}

	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// Suspended, so that no instruction of the program runs (and no child is
	// born) before it is in the job.
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	if err := attach(h, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		windows.CloseHandle(h)
		return nil, err
	}
	return &job{handle: h, cmd: cmd}, nil
}

// attach puts the suspended process in the job and resumes it.
func attach(h windows.Handle, pid int) error {
	ph, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("open process: %w", err)
	}
	defer windows.CloseHandle(ph)
	if err := windows.AssignProcessToJobObject(h, ph); err != nil {
		return fmt.Errorf("assign to job: %w", err)
	}
	if r, _, _ := ntResumeProcess.Call(uintptr(ph)); r != 0 { // an NTSTATUS: 0 is success
		return errors.New("could not resume the process")
	}
	return nil
}

func (j *job) Kill() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		if j.cmd.Process != nil {
			_ = j.cmd.Process.Kill()
		}
		return nil
	}
	return windows.TerminateJobObject(j.handle, 1)
}

func (j *job) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return nil
	}
	err := windows.CloseHandle(j.handle) // kill on close
	j.handle = 0
	return err
}
