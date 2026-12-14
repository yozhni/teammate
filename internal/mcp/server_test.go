package mcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/parser"
)

const testMaxFileSize = 50 * 1024 * 1024

func createTestReadyIndexer(t *testing.T) *ReadyIndexer {
	t.Helper()

	cfg := config.DefaultConfig()
	cfg.Indexing.IndexPath = t.TempDir()

	idx, err := index.CreateIndexer(cfg)
	if err != nil {
		t.Skipf("skip: cannot create indexer (Ollama required): %v", err)
	}
	t.Cleanup(func() {
		if err := idx.Close(); err != nil {
			t.Logf("cleanup: close idx: %v", err)
		}
	})

	readyIdx := CreateReadyIndexer()
	readyIdx.Set(idx)
	return readyIdx
}

func createTestFile(t *testing.T, relPath, content string) string {
	t.Helper()
	dir := filepath.Dir(relPath)
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(relPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(relPath) })
	return relPath
}

func createTestRequest(args map[string]any) mcp.CallToolRequest {
	return mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: args,
		},
	}
}

func createTestPromptRequest(name string, args map[string]string) mcp.GetPromptRequest {
	return mcp.GetPromptRequest{
		Params: mcp.GetPromptParams{
			Name:      name,
			Arguments: args,
		},
	}
}

func createTestResourceRequest(uri string) mcp.ReadResourceRequest {
	return mcp.ReadResourceRequest{
		Params: mcp.ReadResourceParams{
			URI: uri,
		},
	}
}

func TestCreateMCPServer(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	s := CreateMCPServer(readyIdx, parser.CreateParser(), 0, WritePolicy{})

	if s == nil {
		t.Fatal("NewMCPServer returned nil")
	}
}

func TestToolDefinitions(t *testing.T) {
	tools := []struct {
		name        string
		description string
	}{
		{"search", "Search indexed code and documentation"},
		{"find_definition", "Find where a function, type, or variable is defined"},
		{"find_references", "Find all usages/references"},
		{"search_nodes", "Search functions and types by name pattern"},
		{"read_file", "Read file content"},
		{"list_files", "List project files"},
		{"get_structure", "Get AST structure of a file"},
		{"get_callers", "Find all functions that call a given function"},
		{"get_callees", "Find all functions that a given function calls"},
		{"get_implementors", "Find all types that implement a given interface"},
		{"get_dependencies", "Get package dependencies"},
		{"get_node_context", "Get full context for a function"},
		{"status", "Get project index statistics"},
	}

	for _, tt := range tools {
		t.Run(tt.name, func(t *testing.T) {
			tool := getToolByName(tt.name)
			if tool == nil {
				t.Fatalf("tool %q not found", tt.name)
			}
			if tool.Name != tt.name {
				t.Errorf("tool name = %q, want %q", tool.Name, tt.name)
			}
		})
	}
}

func getToolByName(name string) *mcp.Tool {
	switch name {
	case "search":
		t := searchTool()
		return &t
	case "find_definition":
		t := findDefinitionTool()
		return &t
	case "find_references":
		t := findReferencesTool()
		return &t
	case "search_nodes":
		t := searchNodesTool()
		return &t
	case "read_file":
		t := readFileTool()
		return &t
	case "list_files":
		t := listFilesTool()
		return &t
	case "get_structure":
		t := getStructureTool()
		return &t
	case "get_callers":
		t := getCallersTool()
		return &t
	case "get_callees":
		t := getCalleesTool()
		return &t
	case "get_implementors":
		t := getImplementorsTool()
		return &t
	case "get_dependencies":
		t := getDependenciesTool()
		return &t
	case "get_node_context":
		t := getNodeContextTool()
		return &t
	case "status":
		t := statusTool()
		return &t
	}
	return nil
}

func TestSearchTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleSearch(readyIdx)

	req := createTestRequest(map[string]any{
		"query": "nonexistent query that should return empty",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestFindDefinitionTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleFindDefinition(readyIdx)

	req := createTestRequest(map[string]any{
		"name": "nonexistent",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestFindReferencesTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleFindReferences(readyIdx)

	req := createTestRequest(map[string]any{
		"name": "nonexistent",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestSearchNodesTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleSearchNodes(readyIdx)

	req := createTestRequest(map[string]any{
		"query": "nonexistent",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestReadFileTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleReadFile(readyIdx, testMaxFileSize)

	tmpFile := createTestFile(t, "testdata_read/test.go", "package main\n\nfunc main() {}\n")

	req := createTestRequest(map[string]any{
		"path": tmpFile,
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if result.IsError {
		t.Error("handler returned error result for valid file")
	}
}

func TestReadFileTool_WithLineRange(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleReadFile(readyIdx, testMaxFileSize)

	content := "line 1\nline 2\nline 3\nline 4\nline 5\n"
	tmpFile := createTestFile(t, "testdata_read/lines.go", content)

	req := createTestRequest(map[string]any{
		"path":       tmpFile,
		"start_line": 2,
		"end_line":   4,
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestReadFileTool_NotFound(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleReadFile(readyIdx, testMaxFileSize)

	req := createTestRequest(map[string]any{
		"path": "nonexistent/file.go",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should return error for nonexistent file")
	}
}

func TestReadFileTool_PathTraversal(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleReadFile(readyIdx, testMaxFileSize)

	req := createTestRequest(map[string]any{
		"path": "../../etc/passwd",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should reject path with '..'")
	}
}

func TestReadFileTool_TooLarge(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleReadFile(readyIdx, testMaxFileSize)

	tmpFile := filepath.Join("testdata_read", "large.bin")
	if err := os.MkdirAll("testdata_read", 0755); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, testMaxFileSize+1)
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(tmpFile) })

	req := createTestRequest(map[string]any{
		"path": tmpFile,
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should reject file > 50MB")
	}
}

func TestReadFileTool_DirectoryPath(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleReadFile(readyIdx, testMaxFileSize)

	if err := os.MkdirAll("testdata_read/dir", 0755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll("testdata_read/dir") })

	req := createTestRequest(map[string]any{
		"path": "testdata_read/dir",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should return error for directory path")
	}
}

func TestReadFileTool_Symlink(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleReadFile(readyIdx, testMaxFileSize)

	if err := os.MkdirAll("testdata_read", 0755); err != nil {
		t.Fatal(err)
	}
	target := "testdata_read/target.go"
	if err := os.WriteFile(target, []byte("package main"), 0644); err != nil {
		t.Fatal(err)
	}
	symlink := "testdata_read/link.go"
	if err := os.Symlink(target, symlink); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Remove(symlink)
		os.Remove(target)
	})

	req := createTestRequest(map[string]any{
		"path": symlink,
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should return error for symlink")
	}
}

func TestListFilesTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleListFiles(readyIdx)

	if err := os.MkdirAll("testdata_list", 0755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll("testdata_list") })

	req := createTestRequest(map[string]any{
		"path": "testdata_list",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestListFilesTool_WithExtension(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleListFiles(readyIdx)

	if err := os.MkdirAll("testdata_list_ext", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("testdata_list_ext", "test.go"), []byte("package main"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("testdata_list_ext", "test.py"), []byte("print()"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll("testdata_list_ext") })

	req := createTestRequest(map[string]any{
		"path":      "testdata_list_ext",
		"extension": ".go",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestListFilesTool_PathTraversal(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleListFiles(readyIdx)

	req := createTestRequest(map[string]any{
		"path": "../../etc",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should reject path with '..'")
	}
}

func TestListFilesTool_FilePath(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleListFiles(readyIdx)

	tmpFile := createTestFile(t, "testdata_list/file.go", "package main")

	req := createTestRequest(map[string]any{
		"path": tmpFile,
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should return error for file path")
	}
}

func TestGetStructureTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleGetStructure(readyIdx, parser.CreateParser())

	content := "package main\n\nfunc main() {}\n"
	tmpFile := createTestFile(t, "testdata_struct/test.go", content)

	req := createTestRequest(map[string]any{
		"path": tmpFile,
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestGetStructureTool_DirectoryPath(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleGetStructure(readyIdx, parser.CreateParser())

	if err := os.MkdirAll("testdata_struct/dir", 0755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll("testdata_struct/dir") })

	req := createTestRequest(map[string]any{
		"path": "testdata_struct/dir",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should return error for directory path")
	}
}

func TestGetStructureTool_NotFound(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleGetStructure(readyIdx, parser.CreateParser())

	req := createTestRequest(map[string]any{
		"path": "nonexistent/file.go",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should return error for nonexistent file")
	}
}

func TestGetStructureTool_PathTraversal(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleGetStructure(readyIdx, parser.CreateParser())

	req := createTestRequest(map[string]any{
		"path": "../../etc/passwd",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if !result.IsError {
		t.Error("handler should reject path with '..'")
	}
}

func TestGetCallersTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleGetCallers(readyIdx)

	req := createTestRequest(map[string]any{
		"name": "nonexistent",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestGetCalleesTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleCallees(readyIdx)

	req := createTestRequest(map[string]any{
		"name": "nonexistent",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestGetImplementorsTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleImplementors(readyIdx)

	req := createTestRequest(map[string]any{
		"name": "nonexistent",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestGetDependenciesTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleDependencies(readyIdx)

	req := createTestRequest(map[string]any{
		"package": "nonexistent",
		"scope":   "all",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestGetNodeContextTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleNodeContext(readyIdx)

	req := createTestRequest(map[string]any{
		"name": "nonexistent",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestStatusTool(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleStatus(readyIdx)

	req := createTestRequest(map[string]any{})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
}

func TestHandleProjectInfo(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleProjectInfo(readyIdx)

	req := createTestResourceRequest("project://info")

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if len(result) == 0 {
		t.Fatal("handler returned empty result")
	}
	if result[0].(mcp.TextResourceContents).MIMEType != "application/json" {
		t.Errorf("MIMEType = %q, want %q", result[0].(mcp.TextResourceContents).MIMEType, "application/json")
	}
}

func TestHandleProjectGraph(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleProjectGraph(readyIdx)

	req := createTestResourceRequest("project://graph")

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if len(result) == 0 {
		t.Fatal("handler returned empty result")
	}
}

func TestHandleSearchResource(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleSearchResource(readyIdx)

	req := createTestResourceRequest("project://search/test+query")

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if len(result) == 0 {
		t.Fatal("handler returned empty result")
	}
}

func TestHandleCodeReviewPrompt(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleCodeReviewPrompt(readyIdx)

	req := createTestPromptRequest("code_review", map[string]string{
		"file_path": "main.go",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if len(result.Messages) == 0 {
		t.Fatal("handler returned no messages")
	}
}

func TestHandleExplainPrompt(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleExplainPrompt(readyIdx)

	req := createTestPromptRequest("explain", map[string]string{
		"file_path":     "main.go",
		"function_name": "main",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if len(result.Messages) == 0 {
		t.Fatal("handler returned no messages")
	}
}

func TestHandleExplainPrompt_WholeFile(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleExplainPrompt(readyIdx)

	req := createTestPromptRequest("explain", map[string]string{
		"file_path": "main.go",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if len(result.Messages) == 0 {
		t.Fatal("handler returned no messages")
	}
}

func TestHandleRefactorPrompt(t *testing.T) {
	readyIdx := createTestReadyIndexer(t)
	handler := handleRefactorPrompt(readyIdx)

	req := createTestPromptRequest("refactor", map[string]string{
		"file_path": "main.go",
		"goal":      "improve readability",
	})

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if result == nil {
		t.Fatal("handler returned nil result")
	}
	if len(result.Messages) == 0 {
		t.Fatal("handler returned no messages")
	}
}

func TestContextHelpers(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Indexing.IndexPath = t.TempDir()

	idx, err := index.CreateIndexer(cfg)
	if err != nil {
		t.Skipf("skip: cannot create indexer (Ollama required): %v", err)
	}
	t.Cleanup(func() {
		if err := idx.Close(); err != nil {
			t.Logf("cleanup: close idx: %v", err)
		}
	})

	ctx := ContextWithIndexer(context.Background(), idx)
	got := IndexerFromContext(ctx)
	if got != idx {
		t.Error("IndexerFromContext did not return the same indexer")
	}

	empty := IndexerFromContext(context.Background())
	if empty != nil {
		t.Error("IndexerFromContext should return nil for empty context")
	}
}

func TestValidatePath(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{"valid relative", "src/main.go", false},
		{"valid absolute", "/tmp/test.go", true},
		{"path traversal", "../../etc/passwd", true},
		{"embedded traversal", "src/../../etc/passwd", true},
		{"clean path", "src/../src/main.go", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := validatePath(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("validatePath(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
		})
	}
}
