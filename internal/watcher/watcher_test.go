package watcher

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

func TestShouldHandle(t *testing.T) {
	dir := t.TempDir()
	w, err := CreateWatcher(dir, 50*time.Millisecond, config.DefaultConfig().Indexing.ExcludeDirs)
	if err != nil {
		t.Fatal(err)
	}
	defer w.watcher.Close() //nolint:errcheck

	tests := []struct {
		name     string
		path     string
		expected bool
	}{
		{"go file", "main.go", true},
		{"python file", "script.py", true},
		{"javascript file", "app.js", true},
		{"typescript file", "index.ts", true},
		{"rust file", "lib.rs", true},
		{"java file", "Main.java", true},
		{"text file", "readme.txt", false},
		{"markdown file", "doc.md", true},
		{"go file in git", ".git/main.go", false},
		{"go file in vendor", "vendor/github.com/foo.go", false},
		{"go file in node_modules", "node_modules/pkg/index.js", false},
		{"test file", "main_test.go", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := w.shouldHandle(tt.path)
			if result != tt.expected {
				t.Errorf("shouldHandle(%q) = %v, want %v", tt.path, result, tt.expected)
			}
		})
	}
}

func TestDebounceGroupsEvents(t *testing.T) {
	dir := t.TempDir()

	w, err := CreateWatcher(dir, 250*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.watcher.Close() //nolint:errcheck

	var (
		mu      sync.Mutex
		count   int
		handler = func(_ string) {
			mu.Lock()
			count++
			mu.Unlock()
		}
	)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	go func() { w.Watch(ctx, handler) }() //nolint:errcheck // fire-and-forget goroutine

	time.Sleep(50 * time.Millisecond)

	// Rapid writes well within the debounce window must collapse to one call.
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(filepath.Join(dir, "test.go"), []byte("package main"), 0644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	time.Sleep(600 * time.Millisecond)

	mu.Lock()
	if count != 1 {
		t.Errorf("expected 1 handler call, got %d", count)
	}
	mu.Unlock()
}

func TestDebounceResetsTimer(t *testing.T) {
	dir := t.TempDir()

	w, err := CreateWatcher(dir, 250*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.watcher.Close() //nolint:errcheck

	var (
		mu      sync.Mutex
		count   int
		handler = func(_ string) {
			mu.Lock()
			count++
			mu.Unlock()
		}
	)

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	go func() { w.Watch(ctx, handler) }() //nolint:errcheck // fire-and-forget goroutine

	time.Sleep(50 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(dir, "test.go"), []byte("package main"), 0644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(dir, "test.go"), []byte("package main\n// updated"), 0644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(600 * time.Millisecond)

	mu.Lock()
	if count != 1 {
		t.Errorf("expected 1 handler call, got %d", count)
	}
	mu.Unlock()
}

func TestExcludedDirsIgnored(t *testing.T) {
	dir := t.TempDir()

	gitDir := filepath.Join(dir, ".git")
	if err := os.Mkdir(gitDir, 0755); err != nil {
		t.Fatal(err)
	}

	vendorDir := filepath.Join(dir, "vendor")
	if err := os.Mkdir(vendorDir, 0755); err != nil {
		t.Fatal(err)
	}

	w, err := CreateWatcher(dir, 50*time.Millisecond, config.DefaultConfig().Indexing.ExcludeDirs)
	if err != nil {
		t.Fatal(err)
	}
	defer w.watcher.Close() //nolint:errcheck

	var (
		mu      sync.Mutex
		count   int
		handler = func(_ string) {
			mu.Lock()
			count++
			mu.Unlock()
		}
	)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	go func() { w.Watch(ctx, handler) }() //nolint:errcheck // fire-and-forget goroutine

	time.Sleep(50 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(gitDir, "config.go"), []byte("package git"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vendorDir, "lib.go"), []byte("package vendor"), 0644); err != nil {
		t.Fatal(err)
	}

	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	if count != 0 {
		t.Errorf("expected 0 handler calls for excluded dirs, got %d", count)
	}
	mu.Unlock()
}

func TestContextCancellation(t *testing.T) {
	dir := t.TempDir()

	w, err := CreateWatcher(dir, 50*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.watcher.Close() //nolint:errcheck

	handler := func(path string) {}

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error)
	go func() {
		done <- w.Watch(ctx, handler)
	}()

	time.Sleep(50 * time.Millisecond)

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("expected nil error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Watch did not return after context cancellation")
	}
}

func TestSupportedExtensions(t *testing.T) {
	dir := t.TempDir()

	w, err := CreateWatcher(dir, 50*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.watcher.Close() //nolint:errcheck

	var (
		mu      sync.Mutex
		count   int
		handler = func(_ string) {
			mu.Lock()
			count++
			mu.Unlock()
		}
	)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	go func() { w.Watch(ctx, handler) }() //nolint:errcheck // fire-and-forget goroutine

	time.Sleep(50 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "script.py"), []byte("print('hello')"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte("console.log('hello')"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("# Hello"), 0644); err != nil {
		t.Fatal(err)
	}

	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	if count != 3 {
		t.Errorf("expected 3 handler calls for supported extensions, got %d", count)
	}
	mu.Unlock()
}

func TestHandlerInvocationsSerialized(t *testing.T) {
	dir := t.TempDir()

	w, err := CreateWatcher(dir, 20*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.watcher.Close() //nolint:errcheck

	var (
		mu          sync.Mutex
		inFlight    int
		maxInFlight int
		calls       int
	)
	handler := func(_ string) {
		mu.Lock()
		inFlight++
		if inFlight > maxInFlight {
			maxInFlight = inFlight
		}
		calls++
		mu.Unlock()

		time.Sleep(80 * time.Millisecond)

		mu.Lock()
		inFlight--
		mu.Unlock()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	go func() { w.Watch(ctx, handler) }() //nolint:errcheck // fire-and-forget goroutine
	time.Sleep(50 * time.Millisecond)

	// Distinct files trigger independent debounce timers, which would call the
	// handler concurrently without serialization.
	for _, name := range []string{"a.go", "b.go", "c.go"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("package main"), 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Millisecond)
	}
	time.Sleep(600 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if calls == 0 {
		t.Fatal("handler was never called")
	}
	if maxInFlight > 1 {
		t.Errorf("handler ran concurrently: max in-flight = %d", maxInFlight)
	}
}
