package mcp

import (
	"context"

	"github.com/yozhni/teammate/internal/index"
)

type contextKey struct{}

func ContextWithIndexer(ctx context.Context, idx *index.Indexer) context.Context {
	return context.WithValue(ctx, contextKey{}, idx)
}

func IndexerFromContext(ctx context.Context) *index.Indexer {
	idx, _ := ctx.Value(contextKey{}).(*index.Indexer)
	return idx
}
