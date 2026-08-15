package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
)

func getCallersTool() mcp.Tool {
	return mcp.NewTool("get_callers",
		mcp.WithDescription("Find all functions that call a given function"),
		mcp.WithString("name", mcp.Description("Function name"), mcp.Required()),
	)
}

func handleGetCallers(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		name := req.GetString("name", "")
		gq := idx.GraphQuery()

		nodes, err := gq.SearchNodes(name)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search nodes failed: %v", err)), nil
		}

		exact := index.FilterExactNodes(nodes, name)
		callers := index.CollectCallers(gq, exact)

		if len(callers) == 0 {
			return &mcp.CallToolResult{
				Content: []mcp.Content{mcp.TextContent{Type: "text", Text: fmt.Sprintf("No callers found for %s.", name)}},
			}, nil
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "Callers of %s:\n", name)
		for _, c := range callers {
			fmt.Fprintf(&sb, "- %s at %s:%d\n", c.Caller.Name, c.Caller.FilePath, c.Caller.StartLine)
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func getCalleesTool() mcp.Tool {
	return mcp.NewTool("get_callees",
		mcp.WithDescription("Find all functions that a given function calls"),
		mcp.WithString("name", mcp.Description("Function name"), mcp.Required()),
	)
}

func handleCallees(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		name := req.GetString("name", "")
		gq := idx.GraphQuery()

		nodes, err := gq.SearchNodes(name)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search nodes failed: %v", err)), nil
		}

		exact := index.FilterExactNodes(nodes, name)
		callees := index.CollectCallees(gq, exact)

		if len(callees) == 0 {
			return &mcp.CallToolResult{
				Content: []mcp.Content{mcp.TextContent{Type: "text", Text: fmt.Sprintf("No callees found for %s.", name)}},
			}, nil
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "Callees of %s:\n", name)
		for _, c := range callees {
			fmt.Fprintf(&sb, "- %s at %s:%d\n", c.Callee.Name, c.Callee.FilePath, c.Callee.StartLine)
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func getImplementorsTool() mcp.Tool {
	return mcp.NewTool("get_implementors",
		mcp.WithDescription("Find all types that implement a given interface"),
		mcp.WithString("name", mcp.Description("Interface name"), mcp.Required()),
	)
}

func collectImplementors(gq *graph.Query, nodes []*graph.Node, name string, sb *strings.Builder) bool {
	found := false
	for _, n := range nodes {
		implementors, err := gq.FindImplementors(n.ID)
		if err != nil {
			continue
		}
		for _, impl := range implementors {
			if !found {
				fmt.Fprintf(sb, "Implementors of %s:\n", name)
				found = true
			}
			fmt.Fprintf(sb, "- %s at %s:%d\n", impl.Implementor.Name, impl.Implementor.FilePath, impl.Implementor.StartLine)
		}
	}
	return found
}

func handleImplementors(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		name := req.GetString("name", "")
		gq := idx.GraphQuery()

		nodes, err := gq.SearchNodes(name)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search nodes failed: %v", err)), nil
		}

		var sb strings.Builder
		if !collectImplementors(gq, nodes, name, &sb) {
			fmt.Fprintf(&sb, "No implementors found for %s.", name)
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func getDependenciesTool() mcp.Tool {
	return mcp.NewTool("get_dependencies",
		mcp.WithDescription("Get package dependencies (all, external, or internal)"),
		mcp.WithString("package", mcp.Description("Package name"), mcp.Required()),
		mcp.WithString("scope", mcp.Description("Dependency scope"), mcp.Enum("all", "external", "internal")),
	)
}

func handleDependencies(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		pkg := req.GetString("package", "")
		scope := req.GetString("scope", "all")
		gq := idx.GraphQuery()

		var deps []*graph.DependencyResult
		var err error

		switch scope {
		case "external":
			deps, err = gq.FindExternalDependencies(pkg)
		case "internal":
			deps, err = gq.FindInternalDependencies(pkg)
		default:
			deps, err = gq.FindPackageDependencies(pkg)
		}

		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("find dependencies failed: %v", err)), nil
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "Dependencies of %s (%s):\n", pkg, scope)

		for _, dep := range deps {
			external := "internal"
			if dep.IsExternal {
				external = "external"
			}
			fmt.Fprintf(&sb, "- %s [%s]\n", dep.Package.Name, external)
		}

		if len(deps) == 0 {
			sb.WriteString("No dependencies found.")
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func getNodeContextTool() mcp.Tool {
	return mcp.NewTool("get_node_context",
		mcp.WithDescription("Get full context for a function: callers + callees"),
		mcp.WithString("name", mcp.Description("Function name"), mcp.Required()),
	)
}

func handleNodeContext(readyIdx *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idx := readyIdx.Get()
		name := req.GetString("name", "")
		gq := idx.GraphQuery()

		nodes, err := gq.SearchNodes(name)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search nodes failed: %v", err)), nil
		}

		var sb strings.Builder
		found := false

		for _, n := range nodes {
			if !strings.EqualFold(n.Name, name) {
				continue
			}
			nc, err := gq.GetNodeContext(n.ID)
			if err != nil {
				continue
			}
			if !found {
				found = true
			}
			sb.WriteString(index.FormatNodeContext(nc))
		}

		if !found {
			fmt.Fprintf(&sb, "No node context found for %s.", name)
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}
