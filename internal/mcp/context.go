package mcp

import (
	"context"

	"github.com/yozhni/teammate/internal/index"
)

type contextKey struct{}

// ContextWithIndexer returns a new context carrying the given indexer.
func ContextWithIndexer(ctx context.Context, idx *index.Indexer) context.Context {
	return context.WithValue(ctx, contextKey{}, idx)
}

// IndexerFromContext extracts the indexer stored in the context, or nil if absent.
func IndexerFromContext(ctx context.Context) *index.Indexer {
	idx, ok := ctx.Value(contextKey{}).(*index.Indexer)
	if !ok {
		return nil
	}
	return idx
}
