package mcp

import (
	"github.com/mark3labs/mcp-go/server"
	"github.com/yozhni/teammate/internal/index"
)

func CreateMCPServer(readyIdx *ReadyIndexer) *server.MCPServer {
	s := server.NewMCPServer(
		"teammate",
		"0.1.0",
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(true, true),
		server.WithPromptCapabilities(true),
		server.WithLogging(),
	)

	registerTools(s, readyIdx)
	registerResources(s, readyIdx)
	registerPrompts(s, readyIdx)

	return s
}

func ServeStdio(idx *index.Indexer) error {
	readyIdx := CreateReadyIndexer()
	readyIdx.Set(idx)
	s := CreateMCPServer(readyIdx)
	return server.ServeStdio(s)
}

func ServeStdioLazy(readyIdx *ReadyIndexer) error {
	s := CreateMCPServer(readyIdx)
	return server.ServeStdio(s)
}
