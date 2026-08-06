package mcp

import (
	"context"
	"sync"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
)

// IndexSearcher provides code search and graph query capabilities.
// This is the minimal interface needed by MCP tool handlers.
type IndexSearcher interface {
	Search(ctx context.Context, query string, topK int) ([]index.Result, error)
	GraphQuery() *graph.Query
}

// ReadyIndexer wraps an IndexSearcher that loads asynchronously.
// Tool handlers call Get() which blocks until Set() is called.
type ReadyIndexer struct {
	mu  sync.Mutex
	idx IndexSearcher
	ch  chan struct{}
}

// CreateReadyIndexer creates a ReadyIndexer that blocks on Get() until Set() is called.
func CreateReadyIndexer() *ReadyIndexer {
	return &ReadyIndexer{
		ch: make(chan struct{}),
	}
}

// Set provides the loaded indexer and unblocks all waiting Get() calls.
func (r *ReadyIndexer) Set(idx IndexSearcher) {
	r.mu.Lock()
	r.idx = idx
	r.mu.Unlock()
	close(r.ch)
}

// Get blocks until the indexer is ready, then returns it.
func (r *ReadyIndexer) Get() IndexSearcher {
	<-r.ch
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.idx
}
