package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/yozhni/teammate/internal/graph"
)

type nodeInfo struct {
	Name     string
	FilePath string
	Line     int
}

func formatNodeList(title string, nodes []nodeInfo) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s:\n", title)
	for _, n := range nodes {
		fmt.Fprintf(&sb, "- %s at %s:%d\n", n.Name, n.FilePath, n.Line)
	}
	return sb.String()
}

func getCallersTool() mcp.Tool {
	return mcp.NewTool("get_callers",
		mcp.WithDescription("Find all functions that call a given function"),
		mcp.WithString("name", mcp.Description("Function name"), mcp.Required()),
	)
}

func filterExactNodes(nodes []*graph.Node, name string) []*graph.Node {
	var exact []*graph.Node
	for _, n := range nodes {
		if strings.EqualFold(n.Name, name) {
			exact = append(exact, n)
		}
	}
	return exact
}

func collectCallers(gq *graph.Query, nodes []*graph.Node) []nodeInfo {
	var results []nodeInfo
	for _, n := range nodes {
		callers, err := gq.FindCallers(n.ID)
		if err != nil {
			continue
		}
		for _, c := range callers {
			results = append(results, nodeInfo{
				Name:     c.Caller.Name,
				FilePath: c.CallSite,
			})
		}
	}
	return results
}

func collectCallees(gq *graph.Query, nodes []*graph.Node) []nodeInfo {
	var results []nodeInfo
	for _, n := range nodes {
		callees, err := gq.FindCallees(n.ID)
		if err != nil {
			continue
		}
		for _, c := range callees {
			results = append(results, nodeInfo{
				Name:     c.Callee.Name,
				FilePath: c.CallSite,
			})
		}
	}
	return results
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

		exact := filterExactNodes(nodes, name)
		results := collectCallers(gq, exact)

		if len(results) == 0 {
			return &mcp.CallToolResult{
				Content: []mcp.Content{mcp.TextContent{Type: "text", Text: fmt.Sprintf("No callers found for %s.", name)}},
			}, nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: formatNodeList(fmt.Sprintf("Callers of %s", name), results)}},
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

		exact := filterExactNodes(nodes, name)
		results := collectCallees(gq, exact)

		if len(results) == 0 {
			return &mcp.CallToolResult{
				Content: []mcp.Content{mcp.TextContent{Type: "text", Text: fmt.Sprintf("No callees found for %s.", name)}},
			}, nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: formatNodeList(fmt.Sprintf("Callees of %s", name), results)}},
		}, nil
	}
}

func getImplementorsTool() mcp.Tool {
	return mcp.NewTool("get_implementors",
		mcp.WithDescription("Find all types that implement a given interface"),
		mcp.WithString("name", mcp.Description("Interface name"), mcp.Required()),
	)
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

		var results []nodeInfo
		for _, n := range nodes {
			implementors, err := gq.FindImplementors(n.ID)
			if err != nil {
				continue
			}
			for _, impl := range implementors {
				results = append(results, nodeInfo{
					Name:     impl.Implementor.Name,
					FilePath: impl.Implementor.FilePath,
					Line:     impl.Implementor.StartLine,
				})
			}
		}

		if len(results) == 0 {
			return &mcp.CallToolResult{
				Content: []mcp.Content{mcp.TextContent{Type: "text", Text: fmt.Sprintf("No implementors found for %s.", name)}},
			}, nil
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "Implementors of %s:\n", name)
		for _, r := range results {
			fmt.Fprintf(&sb, "- %s at %s:%d\n", r.Name, r.FilePath, r.Line)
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

func formatCallersList(sb *strings.Builder, callers []*graph.CallerResult) {
	sb.WriteString("Callers:\n")
	if len(callers) == 0 {
		sb.WriteString("  (none)\n")
	}
	for _, c := range callers {
		fmt.Fprintf(sb, "  - %s at %s\n", c.Caller.Name, c.CallSite)
	}
}

func formatCalleesList(sb *strings.Builder, callees []*graph.CalleeResult) {
	sb.WriteString("Callees:\n")
	if len(callees) == 0 {
		sb.WriteString("  (none)\n")
	}
	for _, c := range callees {
		fmt.Fprintf(sb, "  - %s at %s\n", c.Callee.Name, c.CallSite)
	}
}

func formatNodeContext(sb *strings.Builder, nc *graph.NodeContext) {
	fmt.Fprintf(sb, "=== %s (%s:%d) ===\n", nc.Node.Name, nc.Node.FilePath, nc.Node.StartLine)
	formatCallersList(sb, nc.Callers)
	formatCalleesList(sb, nc.Callees)
	sb.WriteString("\n")
}

func formatAllNodeContexts(nodes []*graph.Node, name string, gq *graph.Query) string {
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
		formatNodeContext(&sb, nc)
	}

	if !found {
		fmt.Fprintf(&sb, "No node context found for %s.", name)
	}

	return sb.String()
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

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: formatAllNodeContexts(nodes, name, gq)}},
		}, nil
	}
}
