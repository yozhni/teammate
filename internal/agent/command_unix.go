//go:build unix

package agent

import (
	"os/exec"
	"syscall"
)

// prepareCommand puts the child in its own process group so a timeout can
// terminate the whole tree.
func prepareCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
