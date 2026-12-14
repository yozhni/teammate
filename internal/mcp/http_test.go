package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/yozhni/teammate/internal/parser"
)

func newTestHTTPServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts
}

func TestServeHTTP(t *testing.T) {
	readyIdx := CreateReadyIndexer()
	s := CreateMCPServer(readyIdx, parser.CreateParser(), 0, WritePolicy{})
	httpSrv := server.NewStreamableHTTPServer(s)

	ts := newTestHTTPServer(t, httpSrv)

	c, err := client.NewStreamableHttpClient(ts.URL)
	if err != nil {
		t.Fatalf("NewStreamableHttpClient: %v", err)
	}

	ctx := context.Background()
	_, err = c.Initialize(ctx, mcp.InitializeRequest{})
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	t.Cleanup(func() { c.Close() })

	result, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(result.Tools) == 0 {
		t.Fatal("expected at least one tool")
	}
	t.Logf("ListTools: %d tools registered", len(result.Tools))
}
