package main

import (
	"fmt"
	"os"
	"time"
)

// startupTimer reports how long each startup stage of a query takes. It prints
// only when TEAMMATE_DEBUG is set.
type startupTimer struct {
	last time.Time
	on   bool
}

// newStartupTimer starts timing a query from now.
func newStartupTimer() *startupTimer {
	return &startupTimer{last: time.Now(), on: os.Getenv("TEAMMATE_DEBUG") != ""}
}

// mark records the end of a stage and prints its duration when tracing is on.
func (s *startupTimer) mark(stage string) {
	now := time.Now()
	if s.on {
		fmt.Fprintf(os.Stderr, "[startup] %s took=%s\n", stage, now.Sub(s.last).Round(time.Millisecond))
	}
	s.last = now
}
