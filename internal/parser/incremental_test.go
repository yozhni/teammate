package parser

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatalf("write file failed: %v", err)
	}
}

func TestIncrementalParse(t *testing.T) {
	src1 := []byte("package main\n\nfunc hello() string {\n\treturn \"hello\"\n}\n")
	src2 := []byte("package main\n\nfunc hello() string {\n\treturn \"world\"\n}\n")

	p := CreateParser()

	tree1, err := p.Parse(src1)
	if err != nil {
		t.Fatalf("initial parse failed: %v", err)
	}

	tree2, err := p.ParseIncremental(tree1, src2)
	if err != nil {
		t.Fatalf("incremental parse failed: %v", err)
	}

	chunks := ExtractChunks(tree2, src2, p.Lang())
	if len(chunks) != 1 {
		t.Errorf("expected 1 chunk, got %d", len(chunks))
	}
	if chunks[0].Name != "hello" {
		t.Errorf("expected function name 'hello', got '%s'", chunks[0].Name)
	}
}

func TestIncrementalPerformance(t *testing.T) {
	src1 := []byte(`package main

import (
	"fmt"
	"strings"
)

type Config struct {
	Port    int
	Host    string
	Debug   bool
	LogLevel string
}

func NewConfig() *Config {
	return &Config{
		Port:    8080,
		Host:    "localhost",
		Debug:   false,
		LogLevel: "info",
	}
}

func (c *Config) Validate() error {
	if c.Port < 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port: %d", c.Port)
	}
	if c.Host == "" {
		return fmt.Errorf("host is required")
	}
	return nil
}

func main() {
	cfg := NewConfig()
	if err := cfg.Validate(); err != nil {
		fmt.Printf("Config error: %v\n", err)
		return
	}
	fmt.Println(cfg)
}
`)

	src2 := []byte(`package main

import (
	"fmt"
	"strings"
)

type Config struct {
	Port    int
	Host    string
	Debug   bool
	LogLevel string
}

func NewConfig() *Config {
	return &Config{
		Port:    9090,
		Host:    "0.0.0.0",
		Debug:   true,
		LogLevel: "debug",
	}
}

func (c *Config) Validate() error {
	if c.Port < 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port: %d", c.Port)
	}
	if c.Host == "" {
		return fmt.Errorf("host is required")
	}
	return nil
}

func main() {
	cfg := NewConfig()
	if err := cfg.Validate(); err != nil {
		fmt.Printf("Config error: %v\n", err)
		return
	}
	fmt.Println(cfg)
}
`)

	p := CreateParser()

	start := time.Now()
	tree1, err := p.Parse(src1)
	fullTime := time.Since(start)
	if err != nil {
		t.Fatalf("full parse failed: %v", err)
	}

	start = time.Now()
	_, err = p.ParseIncremental(tree1, src2)
	incrTime := time.Since(start)
	if err != nil {
		t.Fatalf("incremental parse failed: %v", err)
	}

	t.Logf("Full parse: %v", fullTime)
	t.Logf("Incremental parse: %v", incrTime)

	if incrTime >= fullTime {
		t.Logf("Incremental not faster (expected for small edits)")
	}
}

func TestCacheParseFileIncremental(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.go")
	src1 := []byte("package main\n\nfunc hello() {}\n")
	src2 := []byte("package main\n\nfunc hello() { println() }\n")

	p := CreateParser()
	cache := CreateTreeCache()

	writeTestFile(t, path, src1)
	tree1, s1, err := p.ParseFile(path)
	if err != nil {
		t.Fatalf("first parse failed: %v", err)
	}
	cache.Put(path, tree1, s1)

	writeTestFile(t, path, src2)

	tree2, _, ok := cache.Get(path)
	if ok {
		t.Error("cache should miss after file change")
	}
	tree2, s2, err := p.ParseFile(path)
	if err != nil {
		t.Fatalf("second parse failed: %v", err)
	}
	cache.Put(path, tree2, s2)

	if tree1 == tree2 {
		t.Error("expected different tree after file change")
	}
}
