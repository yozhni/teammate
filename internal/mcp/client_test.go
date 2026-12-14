package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/parser"
	"github.com/yozhni/teammate/tests/testhelper"
)

func TestMCPServerIntegration(t *testing.T) {
	readyIdx := CreateReadyIndexer()
	s := CreateMCPServer(readyIdx, parser.CreateParser(), 0, WritePolicy{})
	httpSrv := server.NewStreamableHTTPServer(s)

	ts := newTestHTTPServer(t, httpSrv)

	c, err := client.NewStreamableHttpClient(ts.URL)
	if err != nil {
		t.Fatalf("NewStreamableHttpClient: %v", err)
	}
	t.Cleanup(func() { c.Close() })

	ctx := context.Background()

	// Initialize
	result, err := c.Initialize(ctx, mcp.InitializeRequest{})
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if result.ServerInfo.Name != "teammate" {
		t.Errorf("server name: got %q, want %q", result.ServerInfo.Name, "teammate")
	}
	t.Logf("Connected to %s v%s", result.ServerInfo.Name, result.ServerInfo.Version)

	// ListTools
	toolsResult, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(toolsResult.Tools) == 0 {
		t.Fatal("expected at least one tool")
	}
	t.Logf("ListTools: %d tools available", len(toolsResult.Tools))

	toolNames := make(map[string]bool)
	for _, tool := range toolsResult.Tools {
		toolNames[tool.Name] = true
	}

	expectedTools := []string{
		"search", "find_definition", "find_references",
		"read_file", "list_files", "get_structure", "status",
		"get_callers", "get_callees", "get_dependencies",
		"get_implementors", "get_node_context", "search_nodes",
	}
	for _, name := range expectedTools {
		if !toolNames[name] {
			t.Errorf("expected tool %q not found", name)
		}
	}

	// Verify tool schemas
	for _, tool := range toolsResult.Tools {
		if tool.InputSchema.Type != "object" {
			t.Errorf("tool %q schema type: got %q, want %q", tool.Name, tool.InputSchema.Type, "object")
		}
	}
}

func TestMCPServerToolCalls(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping tool call test")
	}

	projectDir := testhelper.EnsureRepo(t, "cobra", "https://github.com/spf13/cobra.git")

	cfg := config.DefaultConfig()
	cfg.Indexing.IndexPath = filepath.Join(t.TempDir(), "index")
	cfg.Indexing.BackupPath = filepath.Join(t.TempDir(), "backups")
	cfg.Indexing.CollectDocs = false

	idx, err := index.CreateIndexer(cfg)
	if err != nil {
		t.Fatalf("CreateIndexer: %v", err)
	}
	t.Cleanup(func() { idx.Close() })

	if _, err := idx.IndexProject(context.Background(), projectDir); err != nil {
		t.Fatalf("IndexProject: %v", err)
	}

	readyIdx := CreateReadyIndexer()
	readyIdx.Set(idx)
	s := CreateMCPServer(readyIdx, parser.CreateParser(), 0, WritePolicy{})
	httpSrv := server.NewStreamableHTTPServer(s)

	ts := newTestHTTPServer(t, httpSrv)

	c, err := client.NewStreamableHttpClient(ts.URL)
	if err != nil {
		t.Fatalf("NewStreamableHttpClient: %v", err)
	}
	t.Cleanup(func() { c.Close() })

	ctx := context.Background()

	_, err = c.Initialize(ctx, mcp.InitializeRequest{})
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	// read_file requires relative paths from project root
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { os.Chdir(origDir) })

	t.Run("search", func(t *testing.T) {
		result, err := c.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "search",
				Arguments: map[string]any{
					"query": "how are commands executed",
					"top_k": 3,
				},
			},
		})
		if err != nil {
			t.Fatalf("CallTool(search): %v", err)
		}
		if len(result.Content) == 0 {
			t.Fatal("search returned no content")
		}
		text := result.Content[0].(mcp.TextContent).Text
		if !strings.Contains(text, "command.go") {
			t.Errorf("search results should mention command.go, got: %s", text[:min(200, len(text))])
		}
		t.Logf("search result: %s", text[:min(500, len(text))])
	})

	t.Run("read_file", func(t *testing.T) {
		result, err := c.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "read_file",
				Arguments: map[string]any{
					"path":       "command.go",
					"start_line": 15,
					"end_line":   20,
				},
			},
		})
		if err != nil {
			t.Fatalf("CallTool(read_file): %v", err)
		}
		if len(result.Content) == 0 {
			t.Fatal("read_file returned no content")
		}
		text := result.Content[0].(mcp.TextContent).Text
		if !strings.Contains(text, "package cobra") {
			t.Errorf("read_file should return cobra source, got: %s", text[:min(200, len(text))])
		}
		t.Logf("read_file result: %s", text[:min(300, len(text))])
	})

	t.Run("list_files", func(t *testing.T) {
		result, err := c.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "list_files",
				Arguments: map[string]any{
					"path":      ".",
					"extension": ".go",
				},
			},
		})
		if err != nil {
			t.Fatalf("CallTool(list_files): %v", err)
		}
		if len(result.Content) == 0 {
			t.Fatal("list_files returned no content")
		}
		text := result.Content[0].(mcp.TextContent).Text
		if !strings.Contains(text, "command.go") {
			t.Errorf("list_files should include command.go, got: %s", text[:min(200, len(text))])
		}
		t.Logf("list_files result: %s", text[:min(300, len(text))])
	})

	t.Run("status", func(t *testing.T) {
		result, err := c.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "status",
			},
		})
		if err != nil {
			t.Fatalf("CallTool(status): %v", err)
		}
		if len(result.Content) == 0 {
			t.Fatal("status returned no content")
		}
		text := result.Content[0].(mcp.TextContent).Text
		if !strings.Contains(text, "Graph nodes") {
			t.Errorf("status should show graph stats, got: %s", text[:min(200, len(text))])
		}
		t.Logf("status result: %s", text)
	})
}
