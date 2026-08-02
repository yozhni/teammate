package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
)

func searchTool() mcp.Tool {
	return mcp.NewTool("search",
		mcp.WithDescription("Search indexed code and documentation by natural language query"),
		mcp.WithString("query", mcp.Description("Natural language search query"), mcp.Required()),
		mcp.WithNumber("top_k", mcp.Description("Number of results to return"), mcp.DefaultNumber(10), mcp.Max(100)),
	)
}

func handleSearch(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		query := req.GetString("query", "")
		topK := req.GetInt("top_k", 10)

		results, err := idx.Search(ctx, query, topK)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search failed: %v", err)), nil
		}

		var sb strings.Builder
		for i, r := range results {
			fmt.Fprintf(&sb, "%d. %s:%d-%d [%s] %s (score: %.4f)\n",
				i+1, r.FilePath, r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName, r.Score)
			if r.Snippet != "" {
				snippet := r.Snippet
				if len(snippet) > 500 {
					snippet = snippet[:500] + "..."
				}
				fmt.Fprintf(&sb, "   %s\n", snippet)
			}
		}

		if len(results) == 0 {
			sb.WriteString("No results found.")
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func findDefinitionTool() mcp.Tool {
	return mcp.NewTool("find_definition",
		mcp.WithDescription("Find where a function, type, or variable is defined"),
		mcp.WithString("name", mcp.Description("Name of the function, type, or variable"), mcp.Required()),
	)
}

func formatGraphDefinitions(exact []*graph.Node) string {
	if len(exact) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("Graph definitions:\n")
	for _, n := range exact {
		fmt.Fprintf(&sb, "- %s [%s] %s:%d-%d\n", n.Name, n.Kind, n.FilePath, n.StartLine, n.EndLine)
	}
	return sb.String()
}

func formatSearchResults(results []index.Result) string {
	if len(results) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("Code search results:\n")
	for _, r := range results {
		fmt.Fprintf(&sb, "- %s:%d-%d [%s] %s\n", r.FilePath, r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName)
	}
	return sb.String()
}

func handleFindDefinition(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		name := req.GetString("name", "")

		gq := idx.GraphQuery()

		allNodes, err := gq.SearchNodes(name)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search nodes failed: %v", err)), nil
		}

		exact := filterExactNodes(allNodes, name)

		results, err := idx.Search(ctx, name, 5)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("code search failed: %v", err)), nil
		}

		var sb strings.Builder
		sb.WriteString(formatGraphDefinitions(exact))
		sb.WriteString(formatSearchResults(results))

		if len(exact) == 0 && len(results) == 0 {
			sb.WriteString("No definitions found.")
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func findReferencesTool() mcp.Tool {
	return mcp.NewTool("find_references",
		mcp.WithDescription("Find all usages/references of a function, type, or variable"),
		mcp.WithString("name", mcp.Description("Name to find references for"), mcp.Required()),
	)
}

func collectGraphReferences(gq *graph.Query, nodes []*graph.Node, name string) string {
	var callers []*graph.CallerResult
	for _, n := range nodes {
		nodeCallers, err := gq.FindCallers(n.ID)
		if err != nil {
			continue
		}
		callers = append(callers, nodeCallers...)
	}

	if len(callers) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("References:\n")
	for _, c := range callers {
		fmt.Fprintf(&sb, "- %s calls %s at %s\n", c.Caller.Name, name, c.CallSite)
	}
	return sb.String()
}

func formatCodeReferences(results []index.Result) string {
	if len(results) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("Code search results:\n")
	for _, r := range results {
		fmt.Fprintf(&sb, "- %s:%d-%d [%s] %s\n", r.FilePath, r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName)
	}
	return sb.String()
}

func handleFindReferences(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		name := req.GetString("name", "")

		gq := idx.GraphQuery()

		nodes, err := gq.SearchNodes(name)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search nodes failed: %v", err)), nil
		}

		var sb strings.Builder
		sb.WriteString(collectGraphReferences(gq, nodes, name))

		codeResults, err := idx.Search(ctx, "calls "+name, 10)
		if err == nil {
			sb.WriteString(formatCodeReferences(codeResults))
		}

		if sb.Len() == 0 {
			sb.WriteString("No references found.")
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func searchNodesTool() mcp.Tool {
	return mcp.NewTool("search_nodes",
		mcp.WithDescription("Search functions and types by name pattern"),
		mcp.WithString("query", mcp.Description("Name pattern to search for"), mcp.Required()),
	)
}

func handleSearchNodes(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		query := req.GetString("query", "")

		gq := idx.GraphQuery()

		nodes, err := gq.SearchNodes(query)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search nodes failed: %v", err)), nil
		}

		var sb strings.Builder
		for _, n := range nodes {
			fmt.Fprintf(&sb, "- %s [%s] %s:%d-%d\n", n.Name, n.Kind, n.FilePath, n.StartLine, n.EndLine)
		}

		if len(nodes) == 0 {
			sb.WriteString("No nodes found.")
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}
