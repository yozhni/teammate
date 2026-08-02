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
	testhelper.EnsureModel(t, "hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0")

	dir := t.TempDir()
	setupTestProject(t, dir)

	cfg := config.DefaultConfig()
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

	bm := CreateBackupManager(idx.indexPath, cfg.Indexing.BackupPath, cfg.Indexing.MaxBackups, cfg.Indexing.BackupVersion)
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
	testhelper.EnsureModel(t, "hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0")

	dir := t.TempDir()
	setupTestProject(t, dir)

	cfg := config.DefaultConfig()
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
	testhelper.EnsureModel(t, "hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0")

	dir := t.TempDir()
	setupTestProject(t, dir)

	cfg := config.DefaultConfig()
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
	testhelper.EnsureModel(t, "hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0")

	dir := t.TempDir()
	setupConfigProject(t, dir)

	cfg := config.DefaultConfig()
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

	// Determinism: same topK returns identical results
	t.Run("determinism", func(t *testing.T) {
		r1, err := idx.Search(context.Background(), "config", 5)
		if err != nil {
			t.Fatalf("Search(config, 5) error: %v", err)
		}
		r2, err := idx.Search(context.Background(), "config", 5)
		if err != nil {
			t.Fatalf("Search(config, 5) error: %v", err)
		}
		for i := range r1 {
			if r1[i].ID != r2[i].ID {
				t.Errorf("position %d: ID mismatch %q vs %q", i, r1[i].ID, r2[i].ID)
			}
			if r1[i].Score != r2[i].Score {
				t.Errorf("position %d: score mismatch %.6f vs %.6f", i, r1[i].Score, r2[i].Score)
			}
		}
	})

	// Consistency: top-5 from topK=10 matches top-5 from topK=30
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

		for i := 0; i < n; i++ {
			if r10[i].ID != r30[i].ID {
				t.Errorf("position %d: ID mismatch topK=10 %q vs topK=30 %q", i, r10[i].ID, r30[i].ID)
			}
			if r10[i].Score != r30[i].Score {
				t.Errorf("position %d: score mismatch topK=10 %.6f vs topK=30 %.6f", i, r10[i].Score, r30[i].Score)
			}
		}
	})
}

func setupConfigProject(t *testing.T, dir string) {
	t.Helper()

	files := map[string]string{
		"config/app.go": `package config

type Config struct {
	Port    int
	Host    string
	Timeout int
	Debug   bool
}

func Load(path string) (*Config, error) {
	return &Config{Port: 8080, Host: "localhost", Timeout: 30}, nil
}

func Validate(cfg *Config) error {
	if cfg.Port <= 0 {
		return &ConfigError{Field: "port", Message: "must be positive"}
	}
	if cfg.Host == "" {
		return &ConfigError{Field: "host", Message: "cannot be empty"}
	}
	return nil
}

type ConfigError struct {
	Field   string
	Message string
}

func (e *ConfigError) Error() string {
	return e.Field + ": " + e.Message
}
`,
		"config/db.go": `package config

type DBConfig struct {
	DSN             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime int
}

func DefaultDBConfig() *DBConfig {
	return &DBConfig{
		DSN:             "postgres://localhost:5432/app",
		MaxOpenConns:    25,
		MaxIdleConns:    5,
		ConnMaxLifetime: 300,
	}
}
`,
		"config/logging.go": `package config

type LogConfig struct {
	Level  string
	Format string
	Output string
}

type MetricsConfig struct {
	Enabled   bool
	Namespace string
	Port      int
}

func DefaultLogConfig() *LogConfig {
	return &LogConfig{Level: "info", Format: "json", Output: "stdout"}
}
`,
		"server/server.go": `package server

type Server struct {
	port    int
	cfg     interface{}
	running bool
}

func New(addr string) *Server {
	return &Server{port: 8080}
}

func (s *Server) Start() error {
	s.running = true
	return nil
}

func (s *Server) Stop() error {
	s.running = false
	return nil
}
`,
		"docs/configuration.md": `# Configuration Guide

The application supports multiple configuration sources:

## App Configuration
- Port: the HTTP server port (default: 8080)
- Host: the bind address (default: localhost)
- Timeout: request timeout in seconds (default: 30)

## Database Configuration
- DSN: the database connection string
- MaxOpenConns: maximum open connections
- ConnMaxLifetime: maximum connection lifetime

## Logging Configuration
- Level: log level (debug, info, warn, error)
- Format: log output format (json, text)
`,
		"docs/README.md": `# Project

A configurable web server with database support.

## Quick Start

1. Create a config file
2. Run the server
3. Configure logging
`,
		"api/handler.go": `package api

type ConfigHandler struct {
	port int
}

func NewConfigHandler(port int) *ConfigHandler {
	return &ConfigHandler{port: port}
}

func (h *ConfigHandler) HandleConfigGet() string {
	return "config data"
}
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
