package index

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/tokenize"
)

// MaxContextTokens is the maximum token budget for assembled context.
// Leaves room for system prompt (~500t) and output (~4000t) in a 32K window.
const MaxContextTokens = 24000

// Context holds all assembled context for a query.
type Context struct {
	Chunks       []Result
	GraphEdges   string
	GraphSummary string // graph section only (for template {context})
	CodeSummary  string // code section only (for template {code})
	Stack        string // detected project stack summary (for template {stack})
	Nodes        []*graph.Node
	Summary      string    // full assembled markdown (backward compat)
	Messages     []Message // chat messages for LLM
}

// ContextBuilder assembles code chunks + graph data for LLM prompts.
type ContextBuilder struct {
	searcher     Searcher
	stackSummary string
}

// CreateContextBuilder creates a ContextBuilder.
func CreateContextBuilder(searcher Searcher) *ContextBuilder {
	return &ContextBuilder{searcher: searcher}
}

// SetStackPath loads the detected project stack from the given file path.
// An empty path is ignored, and missing or unreadable stacks leave the
// {stack} placeholder rendering empty.
func (cb *ContextBuilder) SetStackPath(path string) {
	if path == "" {
		return
	}
	cb.stackSummary = loadStackSummary(filepath.Dir(path))
}

// StackSummary returns the loaded stack summary (empty when unavailable).
func (cb *ContextBuilder) StackSummary() string {
	return cb.stackSummary
}

// Searcher returns the underlying Searcher.
func (cb *ContextBuilder) Searcher() Searcher {
	return cb.searcher
}

// Build assembles context for a query.
func (cb *ContextBuilder) Build(ctx context.Context, query string, topK int) (*Context, error) {
	chunks, err := cb.searcher.Search(ctx, query, topK)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	gq := cb.searcher.GraphQuery()
	nodes, err := gq.SearchNodes(query)
	if err != nil {
		return nil, fmt.Errorf("graph search failed: %w", err)
	}

	graphSummary := cb.buildGraphSummary(gq, nodes)

	chunks = truncateToBudget(chunks, graphSummary, MaxContextTokens)

	codeSummary := formatCodeSummary(chunks)
	summary := formatContext(chunks, graphSummary)

	return &Context{
		Chunks:       chunks,
		GraphEdges:   graphSummary,
		GraphSummary: graphSummary,
		CodeSummary:  codeSummary,
		Stack:        cb.stackSummary,
		Nodes:        nodes,
		Summary:      summary,
	}, nil
}

func (cb *ContextBuilder) buildGraphSummary(gq *graph.Query, nodes []*graph.Node) string {
	if len(nodes) == 0 {
		return "No graph context available."
	}

	var sb strings.Builder
	sb.WriteString("=== Dependency Graph ===\n")

	for _, n := range nodes {
		nc, err := gq.GetNodeContext(n.ID)
		if err != nil {
			continue
		}
		sb.WriteString(FormatNodeContext(nc))
	}

	return sb.String()
}

func formatContext(chunks []Result, graphSummary string) string {
	var sb strings.Builder

	sb.WriteString("## Dependency Graph\n\n")
	sb.WriteString(graphSummary)
	sb.WriteString("\n\n")

	sb.WriteString("## Code Context\n\n")
	sb.WriteString(formatCodeSummary(chunks))

	return sb.String()
}

// formatCodeSummary formats only the code chunks section.
func formatCodeSummary(chunks []Result) string {
	var sb strings.Builder
	if len(chunks) == 0 {
		sb.WriteString("No relevant code found.\n")
	} else {
		for i, r := range chunks {
			fmt.Fprintf(&sb, "### %d. %s:%d-%d [%s] %s\n",
				i+1, r.FilePath, r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName)
			if r.Snippet != "" {
				snippet := r.Snippet
				if len(snippet) > 500 {
					snippet = snippet[:500] + "..."
				}
				fmt.Fprintf(&sb, "```\n%s\n```\n\n", snippet)
			}
		}
	}
	return sb.String()
}

// BuildMessages assembles context and returns chat messages ready for LLM.
// The template may contain {context}, {code}, and {stack} placeholders.
func (cb *ContextBuilder) BuildMessages(ctx context.Context, query string, topK int, template string) (*Context, error) {
	ctxResult, err := cb.Build(ctx, query, topK)
	if err != nil {
		return nil, err
	}

	filled := strings.ReplaceAll(template, "{context}", ctxResult.GraphSummary)
	filled = strings.ReplaceAll(filled, "{code}", ctxResult.CodeSummary)
	filled = strings.ReplaceAll(filled, "{stack}", stackOrUnknown(ctxResult.Stack))

	ctxResult.Messages = []Message{
		{Role: "system", Content: "You are a helpful code assistant. Answer using only the provided context. If the answer is not in the context, say so."},
		{Role: "user", Content: filled},
	}

	return ctxResult, nil
}

// stackOrUnknown returns the stack summary, or a placeholder when undetected.
func stackOrUnknown(summary string) string {
	if summary == "" {
		return "not detected"
	}
	return summary
}

// truncateToBudget removes lowest-scored chunks until estimated tokens fit.
func truncateToBudget(chunks []Result, graph string, maxTokens int) []Result {
	graphTokens := estimateTokens(graph)
	budget := maxTokens - graphTokens - 500

	for i, tokens := 0, 0; i < len(chunks); i++ {
		tokens += estimateTokens(chunks[i].Snippet)
		if tokens > budget {
			return chunks[:i]
		}
	}
	return chunks
}

// EstimateTokens returns the estimated token count for text using the default
// code-aware tokenizer (see internal/tokenize). Callers rely on this being a
// safe (mild over-)estimate so prompts stay within the model's context window.
func EstimateTokens(text string) int {
	return tokenize.Default.Count(text)
}

// estimateTokens is kept for backward compatibility with internal callers.
func estimateTokens(text string) int {
	return EstimateTokens(text)
}
