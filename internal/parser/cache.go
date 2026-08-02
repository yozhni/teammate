package parser

import (
	"os"
	"sync"
	"time"

	gts "github.com/odvcencio/gotreesitter"
)

// CacheEntry holds a cached AST tree along with its source bytes and modification time.
type CacheEntry struct {
	Tree   *gts.Tree
	Source []byte
	Mtime  time.Time
}

// CacheReader defines the interface for reading cached AST trees.
type CacheReader interface {
	Get(path string) (*gts.Tree, []byte, bool)
}

// CacheWriter defines the interface for writing and managing cached AST trees.
type CacheWriter interface {
	Put(path string, tree *gts.Tree, src []byte)
	Invalidate(path string)
	Clear()
}

// TreeCache implements an LRU cache for AST trees with thread-safe access.
type TreeCache struct {
	config  *Config
	entries map[string]*CacheEntry
	order   []string
	mu      sync.RWMutex
}

// CreateTreeCache creates a new TreeCache with default configuration.
func CreateTreeCache() *TreeCache {
	return CreateTreeCacheWithConfig(DefaultConfig())
}

// CreateTreeCacheWithConfig creates a new TreeCache with the specified configuration.
func CreateTreeCacheWithConfig(config *Config) *TreeCache {
	return &TreeCache{
		config:  config,
		entries: make(map[string]*CacheEntry),
		order:   make([]string, 0),
	}
}

// Get retrieves a cached tree and source bytes for the given path, validating the modification time.
func (c *TreeCache) Get(path string) (*gts.Tree, []byte, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, ok := c.entries[path]
	if !ok {
		return nil, nil, false
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, false
	}

	if !info.ModTime().Equal(entry.Mtime) {
		return nil, nil, false
	}

	return entry.Tree, entry.Source, true
}

// Put stores a tree and source bytes in the cache for the given path, evicting if necessary.
func (c *TreeCache) Put(path string, tree *gts.Tree, src []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()

	info, err := os.Stat(path)
	if err != nil {
		return
	}

	c.entries[path] = &CacheEntry{
		Tree:   tree,
		Source: src,
		Mtime:  info.ModTime(),
	}
	c.order = append(c.order, path)
	c.evict()
}

func (c *TreeCache) evict() {
	for len(c.entries) > c.config.MaxCacheEntries {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.entries, oldest)
	}
}

// Invalidate removes the cached entry for the given path from the cache.
func (c *TreeCache) Invalidate(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, path)
	for i, p := range c.order {
		if p == path {
			c.order = append(c.order[:i], c.order[i+1:]...)
			break
		}
	}
}

// Clear removes all entries from the cache.
func (c *TreeCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]*CacheEntry)
	c.order = make([]string, 0)
}

// Size returns the number of entries currently in the cache.
func (c *TreeCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}
