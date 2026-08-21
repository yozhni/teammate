package index

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/tests/testhelper"
)

// TestSearchLatency measures the end-to-end response time of Indexer.Search().
// It requires Ollama to be running with the embed model pulled.
func TestSearchLatency(t *testing.T) {
	testhelper.StartOllama(t)

	cfg := config.DefaultConfig()
	if cfg.LLM.Model == "" {
		t.Skip("no embed model configured")
	}

	testhelper.EnsureModel(t, cfg.LLM.Model)

	// Set up a test project and index it
	dir := t.TempDir()
	src := []byte(`package main

func Login(user string) bool {
	return user != ""
}

func ValidateToken(token string) bool {
	return len(token) > 0
}

func HandleRequest() {
	Login("admin")
	ValidateToken("abc123")
}
`)
	path := filepath.Join(dir, "test.go")
	if err := os.WriteFile(path, src, 0644); err != nil {
		t.Fatal(err)
	}

	cfg.Indexing.IndexPath = filepath.Join(t.TempDir(), "index")
	cfg.Indexing.BackupPath = filepath.Join(t.TempDir(), "backups")

	indexer, err := CreateIndexer(cfg)
	if err != nil {
		t.Fatalf("CreateIndexer() error: %v", err)
	}

	ctx := context.Background()

	// Index the project first
	start := time.Now()
	stats, err := indexer.IndexProject(ctx, dir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}
	indexTime := time.Since(start)
	t.Logf("Indexed %d files, %d chunks in %s", stats.Files, stats.Chunks, indexTime)

	// Parse search budget from config
	searchBudget, err := time.ParseDuration(cfg.Latency.Search)
	if err != nil {
		searchBudget = 2 * time.Second
	}

	// Warm up: first search may be slower
	warmStart := time.Now()
	_, err = indexer.Search(ctx, "authentication", 5)
	if err != nil {
		t.Fatalf("warm search error: %v", err)
	}
	warmTime := time.Since(warmStart)
	t.Logf("Warm search: %s", warmTime)

	// Measure cold search (first query after warm-up)
	queries := []string{
		"login function",
		"validate token",
		"handle request",
		"authentication",
	}

	var totalSearchTime time.Duration
	var maxSearchTime time.Duration

	for _, q := range queries {
		searchStart := time.Now()
		results, err := indexer.Search(ctx, q, 5)
		searchTime := time.Since(searchStart)

		if err != nil {
			t.Errorf("search %q error: %v", q, err)
			continue
		}

		t.Logf("Query %q: %d results in %s", q, len(results), searchTime)

		totalSearchTime += searchTime
		if searchTime > maxSearchTime {
			maxSearchTime = searchTime
		}

		if searchTime > searchBudget {
			t.Errorf("query %q took %s, budget %s", q, searchTime, searchBudget)
		}
	}

	avgSearchTime := totalSearchTime / time.Duration(len(queries))
	t.Logf("Search stats: avg=%s max=%s budget=%s", avgSearchTime, maxSearchTime, searchBudget)
}
