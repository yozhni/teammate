package mcp

import (
	"context"
)

type contextKey struct{}

// ContextWithIndexer returns a new context carrying the given indexer.
func ContextWithIndexer(ctx context.Context, idx IndexSearcher) context.Context {
	return context.WithValue(ctx, contextKey{}, idx)
}

// IndexerFromContext extracts the indexer stored in the context, or nil if absent.
func IndexerFromContext(ctx context.Context) IndexSearcher {
	idx, ok := ctx.Value(contextKey{}).(IndexSearcher)
	if !ok {
		return nil
	}
	return idx
}
