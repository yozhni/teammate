package index

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/tests/testhelper"
)

func TestIndexer_IndexAndSearch(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	testhelper.StartOllama(t)
	cfg := config.DefaultConfig()
	testhelper.EnsureModel(t, cfg.LLM.Model)

	dir := t.TempDir()
	setupTestProject(t, dir)

	cfg.Indexing.IndexPath = filepath.Join(dir, "index")
	cfg.Indexing.BackupPath = filepath.Join(dir, "backups")

	idx, err := CreateIndexer(cfg)
	if err != nil {
		t.Fatalf("CreateIndexer() error: %v", err)
	}

	stats, err := idx.IndexProject(context.Background(), dir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}

	t.Logf("Indexed %d files, %d chunks in %v", stats.Files, stats.Chunks, stats.Duration)

	if stats.Files == 0 {
		t.Error("no files indexed")
	}
	if stats.Chunks == 0 {
		t.Error("no chunks indexed")
	}

	results, err := idx.Search(context.Background(), "authentication login", 5)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}

	t.Logf("Search results for 'authentication login':")
	for i, r := range results {
		t.Logf("  %d. %s:%d-%d [%s] %s (score: %.4f)",
			i+1, r.FilePath, r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName, r.Score)
	}

	if len(results) == 0 {
		t.Error("no search results")
	}

	hasLogin := false
	for _, r := range results {
		if r.ChunkName == "Login" || r.FilePath == "auth/login.go" {
			hasLogin = true
			break
		}
	}
	if !hasLogin {
		t.Error("expected Login function in results")
	}
}

func TestIndexer_BackupAndRestore(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	testhelper.StartOllama(t)

	dir := t.TempDir()

	src := []byte("package main\n\nfunc Hello() string { return \"hello\" }\n")
	path := filepath.Join(dir, "test.go")
	if err := os.WriteFile(path, src, 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	cfg.Indexing.IndexPath = filepath.Join(dir, "index")
	cfg.Indexing.BackupPath = filepath.Join(dir, "backups")

	idx, err := CreateIndexer(cfg)
	if err != nil {
		t.Fatalf("CreateIndexer() error: %v", err)
	}

	_, err = idx.IndexProject(context.Background(), dir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}

	if err := idx.Save(); err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	bm := CreateBackupManager(idx.indexPath, cfg.Indexing.BackupPath, cfg.Indexing.MaxBackups, cfg.Indexing.BackupVersion, cfg.Parser.MaxFileSize)
	backupDir, err := bm.Backup()
	if err != nil {
		t.Fatalf("Backup() error: %v", err)
	}
	t.Logf("Backup created: %s", backupDir)

	if _, err := os.Stat(backupDir); os.IsNotExist(err) {
		t.Fatalf("backup dir does not exist: %s", backupDir)
	}

	newSrc := []byte("package main\n\nfunc Modified() string { return \"modified\" }\n")
	if err := os.WriteFile(path, newSrc, 0644); err != nil {
		t.Fatal(err)
	}

	err = bm.Restore(backupDir)
	if err != nil {
		t.Fatalf("Restore() error: %v", err)
	}

	if _, err := os.Stat(idx.indexPath); os.IsNotExist(err) {
		t.Error("index dir not restored")
	}
}

func TestIndexer_CollectDocsEnabled(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	testhelper.StartOllama(t)
	cfg := config.DefaultConfig()
	testhelper.EnsureModel(t, cfg.LLM.Model)

	dir := t.TempDir()
	setupTestProject(t, dir)

	cfg.Indexing.IndexPath = filepath.Join(dir, "index")
	cfg.Indexing.BackupPath = filepath.Join(dir, "backups")
	cfg.Indexing.CollectDocs = true

	idx, err := CreateIndexer(cfg)
	if err != nil {
		t.Fatalf("CreateIndexer() error: %v", err)
	}

	stats, err := idx.IndexProject(context.Background(), dir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}
	t.Logf("Indexed %d files, %d chunks in %v", stats.Files, stats.Chunks, stats.Duration)

	if stats.Files == 0 {
		t.Error("no files indexed")
	}
	if stats.Chunks == 0 {
		t.Error("no chunks indexed")
	}

	// Search for code — should still work
	codeResults, err := idx.Search(context.Background(), "authentication login", 5)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}
	if len(codeResults) == 0 {
		t.Error("no code search results")
	}

	hasLogin := false
	for _, r := range codeResults {
		if r.ChunkName == "Login" || r.FilePath == "auth/login.go" {
			hasLogin = true
			break
		}
	}
	if !hasLogin {
		t.Error("expected Login function in code results")
	}

	// Search for doc content — should find markdown chunks
	docResults, err := idx.Search(context.Background(), "API routes setup", 10)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}

	docCount := 0
	for _, r := range docResults {
		if strings.HasPrefix(r.ChunkType, "doc_") {
			docCount++
		}
	}
	t.Logf("doc chunks in results: %d/%d", docCount, len(docResults))

	if docCount == 0 {
		t.Error("expected doc chunks in results when CollectDocs=true")
	}
}

func TestIndexer_CollectDocsDisabled(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	testhelper.StartOllama(t)
	cfg := config.DefaultConfig()
	testhelper.EnsureModel(t, cfg.LLM.Model)

	dir := t.TempDir()
	setupTestProject(t, dir)

	cfg.Indexing.IndexPath = filepath.Join(dir, "index")
	cfg.Indexing.BackupPath = filepath.Join(dir, "backups")
	cfg.Indexing.CollectDocs = false

	idx, err := CreateIndexer(cfg)
	if err != nil {
		t.Fatalf("CreateIndexer() error: %v", err)
	}

	stats, err := idx.IndexProject(context.Background(), dir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}
	t.Logf("Indexed %d files, %d chunks in %v", stats.Files, stats.Chunks, stats.Duration)

	if stats.Files == 0 {
		t.Error("no files indexed")
	}

	// Search for code — should still work
	codeResults, err := idx.Search(context.Background(), "authentication login", 5)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}
	if len(codeResults) == 0 {
		t.Error("no code search results")
	}

	hasLogin := false
	for _, r := range codeResults {
		if r.ChunkName == "Login" || r.FilePath == "auth/login.go" {
			hasLogin = true
			break
		}
	}
	if !hasLogin {
		t.Error("expected Login function in code results")
	}

	// Search for doc content — should NOT find any doc chunks
	docResults, err := idx.Search(context.Background(), "API routes setup", 5)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}

	docCount := 0
	for _, r := range docResults {
		if strings.HasPrefix(r.ChunkType, "doc_") {
			docCount++
		}
	}
	t.Logf("doc chunks in results: %d/%d", docCount, len(docResults))

	if docCount > 0 {
		t.Errorf("expected 0 doc chunks when CollectDocs=false, got %d", docCount)
	}
}

func TestIndexer_SearchConsistency(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	testhelper.StartOllama(t)
	cfg := config.DefaultConfig()
	testhelper.EnsureModel(t, cfg.LLM.Model)

	dir := t.TempDir()
	setupTestProject(t, dir)

	cfg.Indexing.IndexPath = filepath.Join(dir, "index")
	cfg.Indexing.BackupPath = filepath.Join(dir, "backups")

	idx, err := CreateIndexer(cfg)
	if err != nil {
		t.Fatalf("CreateIndexer() error: %v", err)
	}

	stats, err := idx.IndexProject(context.Background(), dir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}
	t.Logf("Indexed %d files, %d chunks", stats.Files, stats.Chunks)

	// Determinism: same topK returns identical results (same-scored may swap)
	t.Run("determinism", func(t *testing.T) {
		r1, err := idx.Search(context.Background(), "config", 5)
		if err != nil {
			t.Fatalf("Search(config, 5) error: %v", err)
		}
		r2, err := idx.Search(context.Background(), "config", 5)
		if err != nil {
			t.Fatalf("Search(config, 5) error: %v", err)
		}
		if len(r1) != len(r2) {
			t.Fatalf("result count mismatch: %d vs %d", len(r1), len(r2))
		}
		// Build maps for set comparison (same-scored results may swap)
		m1 := make(map[string]float64, len(r1))
		for _, r := range r1 {
			m1[r.ID] = r.Score
		}
		m2 := make(map[string]float64, len(r2))
		for _, r := range r2 {
			m2[r.ID] = r.Score
		}
		for id, s1 := range m1 {
			if s2, ok := m2[id]; !ok {
				t.Errorf("ID %q in first search but not second", id)
			} else {
				diff := s1 - s2
				if diff < 0 {
					diff = -diff
				}
				if diff > 0.001 {
					t.Errorf("ID %q: score mismatch %.6f vs %.6f (diff %.6f)", id, s1, s2, diff)
				}
			}
		}
	})

	// Consistency: top results from topK=10 matches topK=30
	// Note: ANN search means scores may vary slightly, and same-scored may swap
	t.Run("topK consistency", func(t *testing.T) {
		r10, err := idx.Search(context.Background(), "config", 10)
		if err != nil {
			t.Fatalf("Search(config, 10) error: %v", err)
		}
		r30, err := idx.Search(context.Background(), "config", 30)
		if err != nil {
			t.Fatalf("Search(config, 30) error: %v", err)
		}

		n := len(r10)
		if len(r30) < n {
			n = len(r30)
		}

		// Build maps for set comparison
		ids10 := make(map[string]float64, n)
		for i := 0; i < n; i++ {
			ids10[r10[i].ID] = r10[i].Score
		}
		ids30 := make(map[string]float64, n)
		for i := 0; i < n; i++ {
			ids30[r30[i].ID] = r30[i].Score
		}

		// Check that same IDs appear (allow some variance for ANN)
		for id, score10 := range ids10 {
			if score30, ok := ids30[id]; !ok {
				t.Errorf("ID %q in topK=10 results but not in topK=30", id)
			} else {
				diff := score10 - score30
				if diff < 0 {
					diff = -diff
				}
				if diff > 0.001 {
					t.Errorf("ID %q: score mismatch topK=10 %.6f vs topK=30 %.6f (diff %.6f)", id, score10, score30, diff)
				}
			}
		}
	})
}

func setupTestProject(t *testing.T, dir string) {
	t.Helper()

	files := map[string]string{
		"auth/login.go": `package auth

func Login(username, password string) error {
	if username == "" {
		return fmt.Errorf("username required")
	}
	return nil
}
`,
		"db/database.go": `package db

type Database struct {
	conn *sql.DB
}

func NewDatabase(addr string) (*Database, error) {
	conn, err := sql.Open("postgres", addr)
	if err != nil {
		return nil, err
	}
	return &Database{conn: conn}, nil
}
`,
		"api/routes.go": `package api

func SetupRoutes(r *mux.Router) {
	r.HandleFunc("/login", loginHandler).Methods("POST")
	r.HandleFunc("/users", usersHandler).Methods("GET")
	r.HandleFunc("/users/{id}", userHandler).Methods("GET")
}
`,
		"models/user.go": `package models

type User struct {
	ID       int
	Username string
	Email    string
	Password string
}
`,
		"docs/README.md": `# Project API

This project provides REST API routes for user management.

## Authentication

Use the Login function to authenticate users.

## Routes

- POST /login - authenticate user
- GET /users - list all users
- GET /users/{id} - get user by ID
`,
		"schema.sql": `CREATE TABLE users (
    id SERIAL PRIMARY KEY,
    username VARCHAR(255) NOT NULL,
    email VARCHAR(255) NOT NULL
);

CREATE TABLE sessions (
    id SERIAL PRIMARY KEY,
    user_id INTEGER REFERENCES users(id),
    token VARCHAR(255) NOT NULL
);
`,
	}

	for path, content := range files {
		fullPath := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
}
