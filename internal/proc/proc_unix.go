//go:build unix

package proc

import (
	"os/exec"
	"syscall"
)

// group is a process group: the program is its leader.
type group struct {
	cmd *exec.Cmd
	pid int
}

func start(cmd *exec.Cmd) (Contained, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &group{cmd: cmd, pid: cmd.Process.Pid}, nil
}

func (g *group) Kill() error {
	_ = syscall.Kill(-g.pid, syscall.SIGKILL)
	if g.cmd.Process != nil {
		_ = g.cmd.Process.Kill()
	}
	return nil
}

func (g *group) Close() error { return nil }
