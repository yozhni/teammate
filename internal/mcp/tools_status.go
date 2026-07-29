package mcp

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
)

func statusTool() mcp.Tool {
	return mcp.NewTool("status",
		mcp.WithDescription("Get project index statistics"),
	)
}

func handleStatus(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		gq := idx.GraphQuery()

		stats, err := gq.GetStats()
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("get stats failed: %v", err)), nil
		}

		text := fmt.Sprintf(`Project Index Status:
  Graph nodes:   %d
  Graph edges:   %d
  Packages:      %d`, stats.NodeCount, stats.EdgeCount, stats.PackageCount)

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: text}},
		}, nil
	}
}
