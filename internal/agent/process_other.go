//go:build !unix

package agent

import "os"

// killProcessTree terminates the child on platforms without process groups.
func killProcessTree(process *os.Process) error {
	if process == nil {
		return nil
	}
	return process.Kill()
}
