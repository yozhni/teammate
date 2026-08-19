package memory

import osstat "github.com/mackerelio/go-osstat/memory"

// totalBytes reports the machine's total physical memory via go-osstat, which
// already dispatches per platform internally (darwin, linux, windows, freebsd,
// and a runtime.GOOS error fallback for the rest). Total is used rather than
// transient free/cached: free varies with the resident model and OS file
// cache, which would yield a different budget on every run and conclude a
// loaded model cannot fit. The throughput and OS-reserve constraints keep the
// effective window safe regardless.
func totalBytes() (uint64, error) {
	stats, err := osstat.Get()
	if err != nil {
		return 0, err
	}
	return stats.Total, nil
}
