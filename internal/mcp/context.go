package mcp

import (
	"context"

	"github.com/yozhni/teammate/internal/index"
)

type contextKey struct{}

// ContextWithIndexer returns a new context carrying the given indexer.
func ContextWithIndexer(ctx context.Context, idx index.Searcher) context.Context {
	return context.WithValue(ctx, contextKey{}, idx)
}

// IndexerFromContext extracts the indexer stored in the context, or nil if absent.
func IndexerFromContext(ctx context.Context) index.Searcher {
	idx, ok := ctx.Value(contextKey{}).(index.Searcher)
	if !ok {
		return nil
	}
	return idx
}
