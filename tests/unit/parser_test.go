package unit

import (
	"strings"
	"testing"
	"time"

	"github.com/odvcencio/gotreesitter/grammars"
	"github.com/yozhni/teammate/internal/parser"
	"github.com/yozhni/teammate/tests/testhelper"
)

func TestParseSimple(t *testing.T) {
	src := []byte(`package main

func main() {
	println("hello")
}
`)

	p := parser.CreateParser()
	tree, err := p.Parse(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	if tree.RootNode() == nil {
		t.Fatal("root node is nil")
	}
}

func TestExtractFunctions(t *testing.T) {
	src := []byte(`package main

func Hello() string {
	return "hello"
}

func World() string {
	return "world"
}
`)

	p := parser.CreateParser()
	tree, err := p.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	chunks := parser.ExtractChunks(tree, src, p.Lang())

	funcCount := 0
	for _, c := range chunks {
		if c.Type == parser.ChunkFunction {
			funcCount++
		}
	}

	if funcCount != 2 {
		t.Errorf("expected 2 functions, got %d", funcCount)
	}
}

func TestExtractTypes(t *testing.T) {
	src := []byte(`package main

type User struct {
	ID   int
	Name string
}

type Repository interface {
	Find(id int) (*User, error)
}
`)

	p := parser.CreateParser()
	tree, err := p.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	chunks := parser.ExtractChunks(tree, src, p.Lang())

	typeCount := 0
	for _, c := range chunks {
		if c.Type == parser.ChunkTypeDecl {
			typeCount++
		}
	}

	if typeCount != 2 {
		t.Errorf("expected 2 types, got %d", typeCount)
	}
}

func TestExtractImports(t *testing.T) {
	src := []byte(`package main

import (
	"fmt"
	"net/http"
)

func main() {
	fmt.Println("hello")
}
`)

	p := parser.CreateParser()
	tree, err := p.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	chunks := parser.ExtractChunks(tree, src, p.Lang())

	importCount := 0
	for _, c := range chunks {
		if c.Type == parser.ChunkImport {
			importCount++
		}
	}

	if importCount != 1 {
		t.Errorf("expected 1 import block, got %d", importCount)
	}
}

func TestParseTimeUnder10ms(t *testing.T) {
	src := []byte(`package main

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

func (c *Config) String() string {
	return fmt.Sprintf("Config{Port: %d, Host: %s}", c.Port, c.Host)
}

type User struct {
	ID    int
	Name  string
	Email string
}

func NewUser(id int, name, email string) *User {
	return &User{ID: id, Name: name, Email: email}
}

func (u *User) Validate() error {
	if u.Name == "" {
		return fmt.Errorf("name is required")
	}
	if !strings.Contains(u.Email, "@") {
		return fmt.Errorf("invalid email")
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

	p := parser.CreateParser()
	start := testhelper.CPUTime()
	_, err := p.Parse(src)
	elapsed := testhelper.CPUTime() - start

	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	if elapsed > 10*time.Millisecond {
		t.Errorf("parse time %v exceeded 10ms target", elapsed)
	}
}

func TestDetectLanguage(t *testing.T) {
	tests := []struct {
		filename string
		wantErr  bool
	}{
		{"main.go", false},
		{"app.py", false},
		{"index.js", false},
		{"app.ts", false},
		{"lib.rs", false},
		{"Main.java", false},
		{"unknown.xyz", true},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			_, err := parser.DetectLanguage(tt.filename)
			if (err != nil) != tt.wantErr {
				t.Errorf("DetectLanguage(%q) error = %v, wantErr %v", tt.filename, err, tt.wantErr)
			}
		})
	}
}

func TestParseFileAuto(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		wantLang interface{}
	}{
		{"go", "sample_files/sample.go", grammars.GoLanguage()},
		{"python", "sample_files/sample.py", grammars.PythonLanguage()},
		{"javascript", "sample_files/sample.js", grammars.JavascriptLanguage()},
		{"typescript", "sample_files/sample.ts", grammars.TypescriptLanguage()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parser.CreateParser()
			tree, src, lang, err := p.ParseFileAuto(tt.path)
			if err != nil {
				t.Fatalf("ParseFileAuto(%q) failed: %v", tt.path, err)
			}
			if tree == nil {
				t.Fatal("tree is nil")
			}
			if len(src) == 0 {
				t.Fatal("source is empty")
			}
			if lang == nil {
				t.Fatal("language is nil")
			}

			chunks := parser.ExtractChunks(tree, src, lang)
			if len(chunks) == 0 {
				t.Errorf("no chunks extracted from %s", tt.path)
			}

			t.Logf("%s: %d chunks", tt.name, len(chunks))
			for _, c := range chunks {
				t.Logf("  %-12s %-20s lines %d-%d", c.Type, c.Name, c.StartRow+1, c.EndRow+1)
			}
		})
	}
}

func TestParsePython(t *testing.T) {
	p := parser.CreateParser()
	tree, src, lang, err := p.ParseFileAuto("sample_files/sample.py")
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	chunks := parser.ExtractChunks(tree, src, lang)

	counts := map[parser.ChunkType]int{}
	for _, c := range chunks {
		counts[c.Type]++
	}

	if counts[parser.ChunkFunction] < 1 {
		t.Errorf("expected at least 1 Python function, got %d", counts[parser.ChunkFunction])
	}
	if counts[parser.ChunkTypeDecl] < 1 {
		t.Errorf("expected at least 1 Python class, got %d", counts[parser.ChunkTypeDecl])
	}
	if counts[parser.ChunkImport] < 1 {
		t.Errorf("expected at least 1 Python import, got %d", counts[parser.ChunkImport])
	}
}

func TestParseJavaScript(t *testing.T) {
	p := parser.CreateParser()
	tree, src, lang, err := p.ParseFileAuto("sample_files/sample.js")
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	chunks := parser.ExtractChunks(tree, src, lang)

	counts := map[parser.ChunkType]int{}
	for _, c := range chunks {
		counts[c.Type]++
	}

	if counts[parser.ChunkFunction] < 1 {
		t.Errorf("expected at least 1 JS function, got %d", counts[parser.ChunkFunction])
	}
	if counts[parser.ChunkTypeDecl] < 1 {
		t.Errorf("expected at least 1 JS class, got %d", counts[parser.ChunkTypeDecl])
	}
}

func TestParseTypeScript(t *testing.T) {
	p := parser.CreateParser()
	tree, src, lang, err := p.ParseFileAuto("sample_files/sample.ts")
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	chunks := parser.ExtractChunks(tree, src, lang)

	counts := map[parser.ChunkType]int{}
	for _, c := range chunks {
		counts[c.Type]++
	}

	if counts[parser.ChunkFunction] < 1 {
		t.Errorf("expected at least 1 TS function, got %d", counts[parser.ChunkFunction])
	}
	if counts[parser.ChunkTypeDecl] < 1 {
		t.Errorf("expected at least 1 TS interface/class, got %d", counts[parser.ChunkTypeDecl])
	}
}

func TestExtractChunks_IncludesDocComments(t *testing.T) {
	p := parser.CreateParser()

	src := []byte(`// GetUser retrieves a user by ID from the database.
// Returns error if user not found.
func GetUser(id int) (*User, error) {
	return nil, nil
}

// User represents a system user.
type User struct {
	ID   int
	Name string
}
`)
	tree, err := p.Parse(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	lang := p.Lang()
	chunks := parser.ExtractChunks(tree, src, lang)

	if len(chunks) < 2 {
		t.Fatalf("expected at least 2 chunks, got %d", len(chunks))
	}

	// Find the function chunk
	var funcChunk *parser.Chunk
	for i := range chunks {
		if chunks[i].Name == "GetUser" {
			funcChunk = &chunks[i]
			break
		}
	}
	if funcChunk == nil {
		t.Fatal("GetUser chunk not found")
	}

	// Verify the chunk starts at the doc comment, not the func keyword
	chunkText := string(src[funcChunk.StartByte:funcChunk.EndByte])
	if !strings.Contains(chunkText, "// GetUser retrieves") {
		t.Errorf("chunk should include doc comment, got: %s", truncateForDisplay(chunkText, 100))
	}
	if !strings.Contains(chunkText, "func GetUser") {
		t.Errorf("chunk should include function body, got: %s", truncateForDisplay(chunkText, 100))
	}

	// Find the type chunk
	var typeChunk *parser.Chunk
	for i := range chunks {
		if chunks[i].Name == "User" {
			typeChunk = &chunks[i]
			break
		}
	}
	if typeChunk == nil {
		t.Fatal("User chunk not found")
	}

	typeText := string(src[typeChunk.StartByte:typeChunk.EndByte])
	if !strings.Contains(typeText, "// User represents") {
		t.Errorf("type chunk should include doc comment, got: %s", truncateForDisplay(typeText, 100))
	}
}

func truncateForDisplay(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
