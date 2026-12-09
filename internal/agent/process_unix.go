//go:build unix

package agent

import (
	"os"
	"syscall"
)

// killProcessTree terminates the child and its process group, so a test
// command that spawns compilers or servers cannot outlive the timeout.
func killProcessTree(process *os.Process) error {
	if process == nil {
		return nil
	}
	if err := syscall.Kill(-process.Pid, syscall.SIGKILL); err != nil {
		return process.Kill()
	}
	return nil
}
