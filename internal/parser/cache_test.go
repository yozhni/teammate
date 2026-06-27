package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCacheHit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.go")
	src := []byte("package main\n\nfunc main() {}\n")
	os.WriteFile(path, src, 0644)

	p := New()
	cache := NewTreeCache(p)

	tree1, src1, err := cache.ParseFile(path)
	if err != nil {
		t.Fatalf("first parse failed: %v", err)
	}

	tree2, src2, ok := cache.Get(path)
	if !ok {
		t.Fatal("cache miss after first parse")
	}

	if tree1 != tree2 {
		t.Error("cached tree differs from original")
	}
	if string(src1) != string(src2) {
		t.Error("cached source differs from original")
	}
}

func TestCacheInvalidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.go")
	src := []byte("package main\n\nfunc main() {}\n")
	os.WriteFile(path, src, 0644)

	p := New()
	cache := NewTreeCache(p)

	cache.ParseFile(path)
	if cache.Size() != 1 {
		t.Fatalf("expected 1 cached entry, got %d", cache.Size())
	}

	cache.Invalidate(path)
	if cache.Size() != 0 {
		t.Fatalf("expected 0 cached entries after invalidation, got %d", cache.Size())
	}

	_, _, ok := cache.Get(path)
	if ok {
		t.Error("cache hit after invalidation")
	}
}

func TestCacheMtimeInvalidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.go")
	src := []byte("package main\n\nfunc main() {}\n")
	os.WriteFile(path, src, 0644)

	p := New()
	cache := NewTreeCache(p)

	cache.ParseFile(path)

	time.Sleep(10 * time.Millisecond)

	newSrc := []byte("package main\n\nfunc main() { println() }\n")
	os.WriteFile(path, newSrc, 0644)

	_, _, ok := cache.Get(path)
	if ok {
		t.Error("cache hit after file modification")
	}
}

func TestCacheClear(t *testing.T) {
	dir := t.TempDir()
	path1 := filepath.Join(dir, "a.go")
	path2 := filepath.Join(dir, "b.go")
	src := []byte("package main\n\nfunc main() {}\n")
	os.WriteFile(path1, src, 0644)
	os.WriteFile(path2, src, 0644)

	p := New()
	cache := NewTreeCache(p)

	cache.ParseFile(path1)
	cache.ParseFile(path2)
	if cache.Size() != 2 {
		t.Fatalf("expected 2 cached entries, got %d", cache.Size())
	}

	cache.Clear()
	if cache.Size() != 0 {
		t.Fatalf("expected 0 cached entries after clear, got %d", cache.Size())
	}
}

func TestCacheThreshold_SmallFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "small.go")
	src := []byte("package main\n\nfunc main() {}\n")
	os.WriteFile(path, src, 0644)

	p := New()
	config := &Config{IncrementalThreshold: 1024} // 1KB threshold
	cache := NewTreeCacheWithConfig(p, config)

	tree1, _, err := cache.ParseFile(path)
	if err != nil {
		t.Fatalf("first parse failed: %v", err)
	}

	// Small file should use full parse, not incremental
	newSrc := []byte("package main\n\nfunc main() { println() }\n")
	os.WriteFile(path, newSrc, 0644)

	tree2, _, err := cache.ParseFile(path)
	if err != nil {
		t.Fatalf("second parse failed: %v", err)
	}

	if tree1 == tree2 {
		t.Error("expected different tree after file change")
	}
}

func TestCacheThreshold_LargeFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.go")

	// Create a file larger than threshold (2KB)
	src := []byte("package main\n\nimport \"fmt\"\n\n" + strings.Repeat("func F() { fmt.Println(\"hello\") }\n", 50))
	os.WriteFile(path, src, 0644)

	p := New()
	config := &Config{IncrementalThreshold: 1024} // 1KB threshold
	cache := NewTreeCacheWithConfig(p, config)

	tree1, _, err := cache.ParseFile(path)
	if err != nil {
		t.Fatalf("first parse failed: %v", err)
	}

	// Large file should use incremental parse
	newSrc := []byte("package main\n\nimport \"fmt\"\n\n" + strings.Repeat("func F() { fmt.Println(\"world\") }\n", 50))
	os.WriteFile(path, newSrc, 0644)

	tree2, _, err := cache.ParseFile(path)
	if err != nil {
		t.Fatalf("second parse failed: %v", err)
	}

	if tree1 == tree2 {
		t.Error("expected different tree after file change")
	}
}
