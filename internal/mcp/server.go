package mcp

import (
	"github.com/mark3labs/mcp-go/server"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/parser"
)

// CreateMCPServer builds and returns a configured MCP server with tools, resources, and prompts.
func CreateMCPServer(readyIdx *ReadyIndexer, p parser.Parser, maxFileSize int) *server.MCPServer {
	s := server.NewMCPServer(
		"teammate",
		"0.1.0",
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(true, true),
		server.WithPromptCapabilities(true),
		server.WithLogging(),
	)

	registerTools(s, readyIdx, p, maxFileSize)
	registerResources(s, readyIdx)
	registerPrompts(s, readyIdx)

	return s
}

// ServeStdio starts the MCP server over stdio with an eagerly loaded indexer.
func ServeStdio(idx *index.Indexer, maxFileSize int) error {
	readyIdx := CreateReadyIndexer()
	readyIdx.Set(idx)
	s := CreateMCPServer(readyIdx, parser.CreateParser(), maxFileSize)
	return server.ServeStdio(s)
}

// ServeStdioLazy starts the MCP server over stdio with a lazily initialized indexer.
func ServeStdioLazy(readyIdx *ReadyIndexer, maxFileSize int) error {
	s := CreateMCPServer(readyIdx, parser.CreateParser(), maxFileSize)
	return server.ServeStdio(s)
}

// ServeHTTP starts the MCP server over Streamable HTTP with a lazily initialized indexer.
func ServeHTTP(readyIdx *ReadyIndexer, addr string, maxFileSize int) error {
	s := CreateMCPServer(readyIdx, parser.CreateParser(), maxFileSize)
	httpSrv := server.NewStreamableHTTPServer(s)
	return httpSrv.Start(addr)
}
