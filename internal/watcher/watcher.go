package watcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/yozhni/teammate/internal/index"
)

// Watcher monitors a directory tree for file changes and debounces notifications.
type Watcher struct {
	root          string
	debounce      time.Duration
	watcher       *fsnotify.Watcher
	fileCollector *index.FileCollector
}

// CreateWatcher initializes a Watcher that monitors the given root directory.
func CreateWatcher(root string, debounce time.Duration, excludeDirs []string) (*Watcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	fileCollector := index.CreateFileCollector(excludeDirs, nil)

	if err := w.Add(root); err != nil {
		return nil, errors.Join(err, w.Close())
	}

	if err := addSubdirectories(w, root, fileCollector); err != nil {
		return nil, errors.Join(err, w.Close())
	}

	return &Watcher{
		root:          root,
		debounce:      debounce,
		watcher:       w,
		fileCollector: fileCollector,
	}, nil
}

func addSubdirectories(w *fsnotify.Watcher, root string, collector *index.FileCollector) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || !info.IsDir() {
			return nil
		}

		if filepath.Base(path) != "." && collector.IsExcluded(root, path) {
			return filepath.SkipDir
		}

		if path != root {
			if err := w.Add(path); err != nil {
				return nil
			}
		}

		return nil
	})
}

// debounceSettle is the grace period after a debounce deadline in which
// already-written events are still observed before the handler runs. fsnotify
// delivers events from its own goroutine over an unbuffered channel, so a
// burst written before the deadline can still be waiting there when the
// deadline timer fires; without the grace period a stalled or preempted
// watcher would split one burst into two handler calls.
const debounceSettle = 10 * time.Millisecond

// Watch starts the file watching loop and invokes handler for each debounced
// change. Handler invocations are serialized because the loop calls them
// directly: a slow handler (e.g. re-indexing) never runs concurrently with
// another.
func (w *Watcher) Watch(ctx context.Context, handler func(path string)) (retErr error) {
	defer func() {
		retErr = errors.Join(retErr, w.watcher.Close())
	}()

	return newWatchLoop(w, handler).run(ctx)
}

// debounceTimer wraps a single resettable timer and its receive channel.
type debounceTimer struct {
	timer *time.Timer
	ch    <-chan time.Time
}

// arm starts the timer so it fires after delay, replacing any previous expiry.
func (t *debounceTimer) arm(delay time.Duration) {
	if delay < 0 {
		delay = 0
	}
	if t.timer == nil {
		t.timer = time.NewTimer(delay)
	} else {
		if !t.timer.Stop() {
			select {
			case <-t.timer.C:
			default:
			}
		}
		t.timer.Reset(delay)
	}
	t.ch = t.timer.C
}

// clear detaches the channel after it has fired; the timer stays reusable.
func (t *debounceTimer) clear() {
	t.ch = nil
}

// stop disables the timer and releases it.
func (t *debounceTimer) stop() {
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.ch = nil
}

// watchLoop owns the debounce deadlines and timers in a single goroutine, so
// timer expiry cannot race events that are already queued on the watcher
// channel.
type watchLoop struct {
	watcher  *Watcher
	handler  func(string)
	debounce time.Duration
	pending  map[string]time.Time
	deadline debounceTimer
	settle   debounceTimer
}

// newWatchLoop creates a watchLoop for the given watcher and handler.
func newWatchLoop(w *Watcher, handler func(string)) *watchLoop {
	return &watchLoop{
		watcher:  w,
		handler:  handler,
		debounce: w.debounce,
		pending:  make(map[string]time.Time),
	}
}

// run processes filesystem events and debounced deadlines until ctx is done
// or the underlying watcher channels close.
func (l *watchLoop) run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return l.shutdown()

		case event, ok := <-l.watcher.watcher.Events:
			if !ok {
				return l.shutdown()
			}
			l.handleEvent(event)

		case watchErr, ok := <-l.watcher.watcher.Errors:
			if !ok {
				return l.shutdown()
			}
			fmt.Fprintf(os.Stderr, "watcher error: %v\n", watchErr)

		case <-l.deadline.ch:
			l.onDeadline()

		case <-l.settle.ch:
			l.onSettle()
		}
	}
}

// handleEvent schedules a debounced change for relevant events.
func (l *watchLoop) handleEvent(event fsnotify.Event) {
	if !isRelevantEvent(event) || !l.watcher.shouldHandle(event.Name) {
		return
	}
	l.schedule(event.Name)
}

// schedule extends the deadline for path and cancels any pending settle.
func (l *watchLoop) schedule(path string) {
	l.pending[path] = time.Now().Add(l.debounce)
	l.settle.stop()
	l.armDeadline()
}

// armDeadline points the deadline timer at the earliest pending deadline.
func (l *watchLoop) armDeadline() {
	next, ok := nextDeadline(l.pending)
	if !ok {
		l.deadline.stop()
		return
	}
	l.deadline.arm(time.Until(next))
}

// onDeadline starts the settle window that lets queued events arrive before
// ready paths are handed to the handler.
func (l *watchLoop) onDeadline() {
	l.deadline.clear()
	l.settle.arm(debounceSettle)
}

// onSettle invokes the handler for paths whose debounce deadline has passed
// and arms the timer for any remaining paths.
func (l *watchLoop) onSettle() {
	l.settle.clear()
	for _, path := range duePaths(l.pending, time.Now()) {
		l.handler(path)
	}
	l.armDeadline()
}

// shutdown stops both timers.
func (l *watchLoop) shutdown() error {
	l.deadline.stop()
	l.settle.stop()
	return nil
}

// nextDeadline returns the earliest deadline in pending.
func nextDeadline(pending map[string]time.Time) (time.Time, bool) {
	var next time.Time
	for _, deadline := range pending {
		if next.IsZero() || deadline.Before(next) {
			next = deadline
		}
	}
	return next, !next.IsZero()
}

// duePaths removes and returns, in sorted order, paths whose deadline is at
// or before now.
func duePaths(pending map[string]time.Time, now time.Time) []string {
	ready := make([]string, 0, len(pending))
	for path, deadline := range pending {
		if !deadline.After(now) {
			ready = append(ready, path)
			delete(pending, path)
		}
	}
	sort.Strings(ready)
	return ready
}

func isRelevantEvent(event fsnotify.Event) bool {
	return event.Has(fsnotify.Write) || event.Has(fsnotify.Create)
}

func (w *Watcher) shouldHandle(path string) bool {
	return w.fileCollector.IsSourceFile(path) && !w.fileCollector.IsExcluded(w.root, path)
}
