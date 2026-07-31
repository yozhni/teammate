package watcher

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

var supportedExtensions = map[string]bool{
	".go":  true,
	".py":  true,
	".js":  true,
	".ts":  true,
	".rs":  true,
	".java": true,
}

var excludedDirs = map[string]bool{
	".git":        true,
	"vendor":      true,
	"node_modules": true,
}

type Watcher struct {
	root     string
	debounce time.Duration
	watcher  *fsnotify.Watcher
}

func CreateWatcher(root string, debounce time.Duration) (*Watcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	if err := w.Add(root); err != nil {
		w.Close()
		return nil, err
	}

	if err := addSubdirectories(w, root); err != nil {
		w.Close()
		return nil, err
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

func (w *Watcher) Watch(ctx context.Context, handler func(path string)) error {
	defer w.watcher.Close()

	var (
		mu      sync.Mutex
		pending = make(map[string]*time.Timer)
	)

	for {
		select {
		case <-ctx.Done():
			mu.Lock()
			for _, t := range pending {
				t.Stop()
			}
			mu.Unlock()
			return nil

		case event, ok := <-w.watcher.Events:
			if !ok {
				return nil
			}
			if !event.Has(fsnotify.Write) && !event.Has(fsnotify.Create) {
				continue
			}
			if !shouldHandle(event.Name) {
				continue
			}

			mu.Lock()
			if t, exists := pending[event.Name]; exists {
				t.Stop()
			}
			path := event.Name
			pending[event.Name] = time.AfterFunc(w.debounce, func() {
				mu.Lock()
				delete(pending, path)
				mu.Unlock()
				handler(path)
			})
			mu.Unlock()

		case err, ok := <-w.watcher.Errors:
			if !ok {
				return nil
			}
			_ = err
		}
	}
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
