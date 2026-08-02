package watcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

var supportedExtensions = map[string]bool{
	".go":   true,
	".py":   true,
	".js":   true,
	".ts":   true,
	".rs":   true,
	".java": true,
}

var excludedDirs = map[string]bool{
	".git":         true,
	"vendor":       true,
	"node_modules": true,
}

// Watcher monitors a directory tree for file changes and debounces notifications.
type Watcher struct {
	root     string
	debounce time.Duration
	watcher  *fsnotify.Watcher
}

// CreateWatcher initializes a Watcher that monitors the given root directory.
func CreateWatcher(root string, debounce time.Duration) (*Watcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	if err := w.Add(root); err != nil {
		return nil, errors.Join(err, w.Close())
	}

	if err := addSubdirectories(w, root); err != nil {
		return nil, errors.Join(err, w.Close())
	}

	return &Watcher{
		root:     root,
		debounce: debounce,
		watcher:  w,
	}, nil
}

func addSubdirectories(w *fsnotify.Watcher, root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || !info.IsDir() {
			return nil
		}

		base := filepath.Base(path)
		if excludedDirs[base] {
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
func (w *Watcher) Watch(ctx context.Context, handler func(path string)) (retErr error) {
	defer func() {
		retErr = errors.Join(retErr, w.watcher.Close())
	}()

	var (
		mu      sync.Mutex
		pending = make(map[string]*time.Timer)
	)

	for {
		select {
		case <-ctx.Done():
			w.cancelPending(pending, &mu)
			return nil

		case event, ok := <-w.watcher.Events:
			if !ok {
				return nil
			}
			if !isRelevantEvent(event) || !shouldHandle(event.Name) {
				continue
			}
			w.debouncedHandle(event.Name, handler, pending, &mu)

		case watchErr, ok := <-w.watcher.Errors:
			if !ok {
				return nil
			}
			fmt.Fprintf(os.Stderr, "watcher error: %v\n", watchErr)
		}
	}
}

func (w *Watcher) cancelPending(pending map[string]*time.Timer, mu *sync.Mutex) {
	mu.Lock()
	for _, t := range pending {
		t.Stop()
	}
	mu.Unlock()
}

func (w *Watcher) debouncedHandle(path string, handler func(string), pending map[string]*time.Timer, mu *sync.Mutex) {
	mu.Lock()
	if t, exists := pending[path]; exists {
		t.Stop()
	}
	pending[path] = time.AfterFunc(w.debounce, func() {
		mu.Lock()
		delete(pending, path)
		mu.Unlock()
		handler(path)
	})
	mu.Unlock()
}

func isRelevantEvent(event fsnotify.Event) bool {
	return event.Has(fsnotify.Write) || event.Has(fsnotify.Create)
}

func shouldHandle(path string) bool {
	ext := filepath.Ext(path)
	if !supportedExtensions[ext] {
		return false
	}

	parts := strings.Split(path, string(filepath.Separator))
	for _, part := range parts {
		if excludedDirs[part] {
			return false
		}
	}

	return true
}
