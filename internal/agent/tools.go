package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
)

// maxReadFileWindow caps the number of lines a single read_file call returns.
// A 200-line read is ~2.5k tokens: large enough to be useful, small enough that
// one call cannot consume the whole agent context budget.
const maxReadFileWindow = 200

// CreateDefaultTools returns the standard set of tools available to the agent.
func CreateDefaultTools(searcher index.Searcher, maxFileSize int) []Tool {
	return []Tool{
		&SearchTool{searcher: searcher},
		&GraphQueryTool{searcher: searcher},
		&ReadFileTool{maxFileSize: maxFileSize},
	}
}

// SearchTool searches indexed code by natural language query.
type SearchTool struct {
	searcher index.Searcher
}

// Name returns the tool name.
func (t *SearchTool) Name() string { return "search" }

// Description returns the tool description.
func (t *SearchTool) Description() string {
	return "Search indexed code by natural language query. Args: {\"query\": \"...\", \"top_k\": 8}"
}

// Execute runs the search and returns formatted results.
func (t *SearchTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var params struct {
		Query string `json:"query"`
		TopK  int    `json:"top_k"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return "", fmt.Errorf("parse args: %w", err)
	}
	if params.TopK == 0 {
		params.TopK = 5
	}
	if params.TopK > 8 {
		params.TopK = 8
	}

	results, err := t.searcher.Search(ctx, params.Query, params.TopK)
	if err != nil {
		return "", fmt.Errorf("search: %w", err)
	}

	if len(results) == 0 {
		return "No results found.", nil
	}

	var sb strings.Builder
	for i, r := range results {
		fmt.Fprintf(&sb, "%d. %s:%d-%d [%s] %s (score: %.4f)\n",
			i+1, r.FilePath, r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName, r.Score)
		if r.Snippet != "" {
			snippet := r.Snippet
			if len(snippet) > 300 {
				snippet = snippet[:300] + "..."
			}
			fmt.Fprintf(&sb, "   %s\n", snippet)
		}
	}
	return sb.String(), nil
}

// GraphQueryTool queries the code dependency graph.
type GraphQueryTool struct {
	searcher index.Searcher
}

// Name returns the tool name.
func (t *GraphQueryTool) Name() string { return "graph_query" }

// Description returns the tool description.
func (t *GraphQueryTool) Description() string {
	return "Query the code dependency graph. Args: {\"action\": \"callers|callees|implementors|dependencies\", \"name\": \"...\"}"
}

// Execute runs the graph query and returns formatted results.
func (t *GraphQueryTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var params struct {
		Action string `json:"action"`
		Name   string `json:"name"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return "", fmt.Errorf("parse args: %w", err)
	}

	gq := t.searcher.GraphQuery()
	nodes, err := gq.SearchNodes(params.Name)
	if err != nil {
		return "", fmt.Errorf("search nodes: %w", err)
	}
	if len(nodes) == 0 {
		return fmt.Sprintf("No nodes found matching %q.", params.Name), nil
	}

	node := nodes[0]
	switch params.Action {
	case "callers":
		results, err := gq.FindCallers(node.ID)
		if err != nil {
			return "", fmt.Errorf("find callers: %w", err)
		}
		return formatCallerResults(results), nil
	case "callees":
		results, err := gq.FindCallees(node.ID)
		if err != nil {
			return "", fmt.Errorf("find callees: %w", err)
		}
		return formatCalleeResults(results), nil
	case "implementors":
		results, err := gq.FindImplementors(node.ID)
		if err != nil {
			return "", fmt.Errorf("find implementors: %w", err)
		}
		return formatImplementorResults(results), nil
	case "dependencies":
		results, err := gq.FindPackageDependencies(node.Name)
		if err != nil {
			return "", fmt.Errorf("find dependencies: %w", err)
		}
		return formatDependencyResults(results), nil
	default:
		return "", fmt.Errorf("unknown action: %s (use callers, callees, implementors, or dependencies)", params.Action)
	}
}

func formatCallerResults(results []*graph.CallerResult) string {
	if len(results) == 0 {
		return "No callers found."
	}
	var sb strings.Builder
	for _, r := range results {
		fmt.Fprintf(&sb, "- %s calls target %d at %s\n", r.Caller.Name, r.Edge.TargetID, r.CallSite)
	}
	return sb.String()
}

func formatCalleeResults(results []*graph.CalleeResult) string {
	if len(results) == 0 {
		return "No callees found."
	}
	var sb strings.Builder
	for _, r := range results {
		fmt.Fprintf(&sb, "- %s calls target %d at %s\n", r.Callee.Name, r.Edge.TargetID, r.CallSite)
	}
	return sb.String()
}

func formatImplementorResults(results []*graph.ImplementorResult) string {
	if len(results) == 0 {
		return "No implementors found."
	}
	var sb strings.Builder
	for _, r := range results {
		fmt.Fprintf(&sb, "- %s implements target %d\n", r.Implementor.Name, r.Edge.TargetID)
	}
	return sb.String()
}

func formatDependencyResults(results []*graph.DependencyResult) string {
	if len(results) == 0 {
		return "No dependencies found."
	}
	var sb strings.Builder
	for _, r := range results {
		external := ""
		if r.IsExternal {
			external = " (external)"
		}
		fmt.Fprintf(&sb, "- %s%s\n", r.Package.Name, external)
	}
	return sb.String()
}

// ReadFileTool reads file content at a given path.
type ReadFileTool struct {
	maxFileSize int
}

// Name returns the tool name.
func (t *ReadFileTool) Name() string { return "read_file" }

// Description returns the tool description.
func (t *ReadFileTool) Description() string {
	return "Read file content. Args: {\"path\": \"...\", \"start_line\": 1, \"end_line\": 50}"
}

// Execute reads the file and returns the content.
func (t *ReadFileTool) Execute(_ context.Context, args json.RawMessage) (string, error) {
	var params struct {
		Path      string `json:"path"`
		StartLine int    `json:"start_line"`
		EndLine   int    `json:"end_line"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return "", fmt.Errorf("parse args: %w", err)
	}

	cleaned, err := validateAgentPath(params.Path)
	if err != nil {
		return "", err
	}

	if err := t.checkFileSize(cleaned); err != nil {
		return "", err
	}

	if params.StartLine == 0 {
		params.StartLine = 1
	}

	content, err := os.ReadFile(cleaned)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}

	lines := strings.Split(string(content), "\n")
	if params.EndLine == 0 || params.EndLine > len(lines) {
		params.EndLine = len(lines)
	}
	if params.StartLine > len(lines) {
		return "", fmt.Errorf("start_line %d exceeds file length %d", params.StartLine, len(lines))
	}
	if params.EndLine-params.StartLine > maxReadFileWindow {
		params.EndLine = params.StartLine + maxReadFileWindow
	}

	selected := lines[params.StartLine-1 : params.EndLine]
	var sb strings.Builder
	for i, line := range selected {
		fmt.Fprintf(&sb, "%d: %s\n", params.StartLine+i, line)
	}
	return sb.String(), nil
}

// validateAgentPath cleans the path and rejects absolute paths and ".." components.
func validateAgentPath(path string) (string, error) {
	if filepath.IsAbs(path) {
		return "", fmt.Errorf("absolute paths not allowed")
	}
	cleaned := filepath.Clean(path)
	if strings.Contains(cleaned, "..") {
		return "", fmt.Errorf("path contains '..'")
	}
	return cleaned, nil
}

// checkFileSize rejects files larger than the configured maximum.
func (t *ReadFileTool) checkFileSize(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if t.maxFileSize > 0 && info.Size() > int64(t.maxFileSize) {
		return fmt.Errorf("file too large (max %d bytes)", t.maxFileSize)
	}
	return nil
}
