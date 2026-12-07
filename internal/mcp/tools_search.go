package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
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

		// Use the shared formatter so MCP and the router assemble results identically.
		out := index.FormatSearchResults(results)
		if out == "" {
			out = "No results found."
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: out}},
		}, nil
	}
}

func findDefinitionTool() mcp.Tool {
	return mcp.NewTool("find_definition",
		mcp.WithDescription("Find where a function, type, or variable is defined"),
		mcp.WithString("name", mcp.Description("Name of the function, type, or variable"), mcp.Required()),
	)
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

		exact := index.FilterExactNodes(allNodes, name)

		// An exact graph declaration is authoritative; skip search so a call
		// site or a near name cannot sit next to it. Search is the fallback for
		// declaration kinds the graph does not model.
		var results []index.Result
		if len(exact) == 0 {
			results, err = idx.Search(ctx, name, 5)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("code search failed: %v", err)), nil
			}
		}

		text := index.FormatDefinitionResult(name, exact, results)
		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: text}},
		}, nil
	}
}

func findReferencesTool() mcp.Tool {
	return mcp.NewTool("find_references",
		mcp.WithDescription("Find all usages/references of a function, type, or variable"),
		mcp.WithString("name", mcp.Description("Name to find references for"), mcp.Required()),
	)
}

func handleFindReferences(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		name := req.GetString("name", "")

		gq := idx.GraphQuery()

		callers, err := gq.FindReferenceCallers(name)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("find references failed: %v", err)), nil
		}

		var sb strings.Builder
		sb.WriteString(index.FormatReferences(name, callers))

		// Keep the lexical search as a secondary fallback for languages whose
		// calls the graph does not model. It runs only when the graph found
		// nothing, so it cannot bury resolved call sites in noise.
		if len(callers) == 0 {
			codeResults, err := idx.Search(ctx, "calls "+name, 10)
			if err == nil && len(codeResults) > 0 {
				sb.WriteString(index.FormatCodeReferences(codeResults))
			}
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
