package watcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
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

// Watch starts the file watching loop and invokes handler for each debounced change.
// Handler invocations are serialized so a slow handler (e.g. re-indexing) never
// runs concurrently with another.
func (w *Watcher) Watch(ctx context.Context, handler func(path string)) (retErr error) {
	defer func() {
		retErr = errors.Join(retErr, w.watcher.Close())
	}()

	var (
		mu        sync.Mutex
		handlerMu sync.Mutex
		pending   = make(map[string]*time.Timer)
		lastEvent = make(map[string]time.Time)
	)

	for {
		select {
		case <-ctx.Done():
			w.cancelPending(pending, lastEvent, &mu)
			return nil

		case event, ok := <-w.watcher.Events:
			if !ok {
				return nil
			}
			if !isRelevantEvent(event) || !w.shouldHandle(event.Name) {
				continue
			}
			w.debouncedHandle(event.Name, handler, &handlerMu, pending, lastEvent, &mu)

		case watchErr, ok := <-w.watcher.Errors:
			if !ok {
				return nil
			}
			fmt.Fprintf(os.Stderr, "watcher error: %v\n", watchErr)
		}
	}
}

func (w *Watcher) cancelPending(pending map[string]*time.Timer, lastEvent map[string]time.Time, mu *sync.Mutex) {
	mu.Lock()
	for _, t := range pending {
		t.Stop()
	}
	clear(lastEvent)
	mu.Unlock()
}

func (w *Watcher) debouncedHandle(path string, handler func(string), handlerMu *sync.Mutex, pending map[string]*time.Timer, lastEvent map[string]time.Time, mu *sync.Mutex) {
	mu.Lock()
	if t, exists := pending[path]; exists {
		t.Stop()
	}
	lastEvent[path] = time.Now()
	pending[path] = time.AfterFunc(w.debounce, func() {
		mu.Lock()
		delete(pending, path)
		eventTime := lastEvent[path]
		mu.Unlock()
		if time.Since(eventTime) >= w.debounce {
			handlerMu.Lock()
			defer handlerMu.Unlock()
			handler(path)
		}
	})
	mu.Unlock()
}

func isRelevantEvent(event fsnotify.Event) bool {
	return event.Has(fsnotify.Write) || event.Has(fsnotify.Create)
}

func (w *Watcher) shouldHandle(path string) bool {
	return w.fileCollector.IsSourceFile(path) && !w.fileCollector.IsExcluded(w.root, path)
}
