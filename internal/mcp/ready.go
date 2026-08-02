package mcp

import (
	"sync"

	"github.com/yozhni/teammate/internal/index"
)

// ReadyIndexer wraps an Indexer that loads asynchronously.
// Tool handlers call Get() which blocks until Set() is called.
type ReadyIndexer struct {
	mu  sync.Mutex
	idx *index.Indexer
	ch  chan struct{}
}

// CreateReadyIndexer creates a ReadyIndexer that blocks on Get() until Set() is called.
func CreateReadyIndexer() *ReadyIndexer {
	return &ReadyIndexer{
		ch: make(chan struct{}),
	}
}

// Set provides the loaded indexer and unblocks all waiting Get() calls.
func (r *ReadyIndexer) Set(idx *index.Indexer) {
	r.mu.Lock()
	r.idx = idx
	r.mu.Unlock()
	close(r.ch)
}

// Get blocks until the indexer is ready, then returns it.
func (r *ReadyIndexer) Get() *index.Indexer {
	<-r.ch
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.idx
}
