// Package proc starts a program so that it and everything it starts can be
// ended together: a process group on Unix, a Job Object on Windows. The plugin
// runners, the sandbox runner, the script helper pool and the agent runner use
// it, so a timeout, a cancel or an output cap ends the whole tree.
package proc

import "os/exec"

// Contained is a started program and what it started.
type Contained interface {
	// Kill ends the program and every program it started that is still in the
	// container. It is safe to call more than once, and after the program
	// exited (to end what it left behind).
	Kill() error
	// Close releases the container. On Windows it ends whatever is still in
	// the Job Object (kill on close); on Unix it does nothing. Kill and Close
	// are safe in any order and repeatedly.
	Close() error
}

// Start is cmd.Start in a container. It sets what the container needs on
// cmd.SysProcAttr (so it must be called instead of cmd.Start, and any
// SysProcAttr of the caller is kept), and on Windows no program of the tree
// runs before it is in the Job Object: the process starts suspended, is
// assigned to the job and is then resumed. On an error nothing is running.
func Start(cmd *exec.Cmd) (Contained, error) { return start(cmd) }
