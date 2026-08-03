package testhelper

import (
	"syscall"
	"time"
)

// CPUTime returns the user and system CPU time consumed by this process.
// Measuring CPU time instead of wall time keeps timing assertions immune to
// system load: other processes can stretch the wall clock but cannot inflate
// the CPU time a call actually uses.
func CPUTime() time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	return time.Duration(ru.Utime.Sec)*time.Second +
		time.Duration(ru.Utime.Usec)*time.Microsecond +
		time.Duration(ru.Stime.Sec)*time.Second +
		time.Duration(ru.Stime.Usec)*time.Microsecond
}
