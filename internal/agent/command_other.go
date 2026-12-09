//go:build !unix

package agent

import "os/exec"

// prepareCommand is a no-op where process groups are unavailable.
func prepareCommand(_ *exec.Cmd) {}
