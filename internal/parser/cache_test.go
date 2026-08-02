package parser

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheHit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.go")
	src := []byte("package main\n\nfunc main() {}\n")
	if err := os.WriteFile(path, src, 0644); err != nil {
		t.Fatal(err)
	}

	p := CreateParser()
	cache := CreateTreeCache()

	tree1, src1, err := p.ParseFile(path)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	cache.Put(path, tree1, src1)

	tree2, src2, ok := cache.Get(path)
	if !ok {
		t.Fatal("cache miss after put")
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
	if err := os.WriteFile(path, src, 0644); err != nil {
		t.Fatal(err)
	}

	p := CreateParser()
	cache := CreateTreeCache()

	tree, src, err := p.ParseFile(path)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	cache.Put(path, tree, src)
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
	if err := os.WriteFile(path, src, 0644); err != nil {
		t.Fatal(err)
	}

	p := CreateParser()
	cache := CreateTreeCache()

	tree, src, err := p.ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cache.Put(path, tree, src)

	time.Sleep(10 * time.Millisecond)

	newSrc := []byte("package main\n\nfunc main() { println() }\n")
	if err := os.WriteFile(path, newSrc, 0644); err != nil {
		t.Fatal(err)
	}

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
	if err := os.WriteFile(path1, src, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path2, src, 0644); err != nil {
		t.Fatal(err)
	}

	p := CreateParser()
	cache := CreateTreeCache()

	tree1, src1, err := p.ParseFile(path1)
	if err != nil {
		t.Fatal(err)
	}
	cache.Put(path1, tree1, src1)
	tree2, src2, err := p.ParseFile(path2)
	if err != nil {
		t.Fatal(err)
	}
	cache.Put(path2, tree2, src2)
	if cache.Size() != 2 {
		t.Fatalf("expected 2 cached entries, got %d", cache.Size())
	}

	cache.Clear()
	if cache.Size() != 0 {
		t.Fatalf("expected 0 cached entries after clear, got %d", cache.Size())
	}
}

func TestCacheLRUEviction(t *testing.T) {
	config := &Config{IncrementalThreshold: DefaultIncrementalThreshold, MaxCacheEntries: 3}
	cache := CreateTreeCacheWithConfig(config)
	p := CreateParser()

	for i := 0; i < 5; i++ {
		dir := t.TempDir()
		path := filepath.Join(dir, "test.go")
		src := []byte("package main\n\nfunc main() {}\n")
		if err := os.WriteFile(path, src, 0644); err != nil {
			t.Fatal(err)
		}
		tree, src, err := p.ParseFile(path)
		if err != nil {
			t.Fatal(err)
		}
		cache.Put(path, tree, src)
	}

	if cache.Size() != 3 {
		t.Fatalf("expected 3 entries after LRU eviction, got %d", cache.Size())
	}
}

func TestCacheMaxFileSize(t *testing.T) {
	config := &Config{MaxFileSize: 100}
	_, err := ReadFileSafe("/nonexistent", config.MaxFileSize)
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}
