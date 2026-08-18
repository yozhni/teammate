package index

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

func BenchmarkIndexProject(b *testing.B) {
	tmpDir := b.TempDir()

	// Create test files
	files := map[string]string{
		"main.go":       "package main\n\nfunc main() {}",
		"lib.go":        "package lib\n\nfunc Helper() {}",
		"app.py":        "def main(): pass",
		"service.js":    "function init() {}",
		"component.ts":  "export const x = 1",
		"lib.rs":        "fn main() {}",
		"Main.java":     "class Main {}",
		"README.md":     "# Project\n\nDescription here.",
		"Dockerfile":    "FROM ubuntu:20.04",
		"docs/guide.md": "# Guide\n\nHow to use.",
		"openapi.yaml":  "openapi: 3.0.0",
		"go.mod":        "module example.com/foo",
	}

	for name, content := range files {
		path := filepath.Join(tmpDir, name)
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			b.Fatal(err)
		}
	}

	indexPath := filepath.Join(tmpDir, ".teammate", "index")
	backupPath := filepath.Join(tmpDir, ".teammate", "backups")

	cfg := &config.Config{
		Indexing: config.IndexingConfig{
			IndexPath:     indexPath,
			BackupPath:    backupPath,
			MaxBackups:    1,
			BackupVersion: "1.0",
			CollectDocs:   true,
			ExcludeDirs:   []string{".git", "vendor", "node_modules"},
		},
		LLM: config.LLMConfig{
			Model:          "nomic-embed-text",
			OllamaURL:      "http://localhost:11434",
			EmbedTimeout:   "5m",
			EmbedBatchSize: 32,
		},
		Parser: config.ParserConfig{
			MaxFileSize:     50 * 1024 * 1024,
			MaxCacheEntries: 1000,
		},
		Ranking: config.RankingConfig{
			CodeWeight:    0.3,
			MinSimilarity: 0.1,
		},
	}

	idx, err := CreateIndexer(cfg)
	if err != nil {
		b.Fatal(err)
	}
	defer CloseIndex(idx)

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Reset index for each iteration
		os.RemoveAll(indexPath)
		if err := os.MkdirAll(indexPath, 0700); err != nil {
			b.Fatal(err)
		}

		start := time.Now()
		_, err := idx.IndexProject(ctx, tmpDir)
		if err != nil {
			b.Fatal(err)
		}
		elapsed := time.Since(start)
		b.ReportMetric(float64(elapsed.Milliseconds()), "ms")
	}
}

func BenchmarkBackupCycle(b *testing.B) {
	tmpDir := b.TempDir()

	indexPath := filepath.Join(tmpDir, "index")
	backupPath := filepath.Join(tmpDir, "backups")

	// Create index directory
	if err := os.MkdirAll(indexPath, 0700); err != nil {
		b.Fatal(err)
	}
	if err := os.MkdirAll(backupPath, 0700); err != nil {
		b.Fatal(err)
	}

	// Create fake index components
	for _, name := range indexComponents {
		path := filepath.Join(indexPath, name)
		if err := os.WriteFile(path, []byte("data"), 0644); err != nil {
			b.Fatal(err)
		}
	}

	bm := CreateBackupManager(indexPath, backupPath, 3, "1.0", 0)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := bm.Backup()
		if err != nil {
			b.Fatal(err)
		}
	}
}
