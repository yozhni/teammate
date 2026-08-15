package index

import (
	"context"

	"github.com/yozhni/teammate/internal/graph"
)

// Searcher provides code search and graph query capabilities.
// Used by both MCP server and LLM query pipeline.
type Searcher interface {
	Search(ctx context.Context, query string, topK int) ([]Result, error)
	GraphQuery() *graph.Query
}
