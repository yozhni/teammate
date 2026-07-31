package parser

import (
	"os"
	"sync"
	"time"

	gts "github.com/odvcencio/gotreesitter"
)

type CacheEntry struct {
	Tree   *gts.Tree
	Source []byte
	Mtime  time.Time
}

type CacheReader interface {
	Get(path string) (*gts.Tree, []byte, bool)
}

type CacheWriter interface {
	Put(path string, tree *gts.Tree, src []byte)
	Invalidate(path string)
	Clear()
}

type TreeCache struct {
	config  *Config
	entries map[string]*CacheEntry
	order   []string
	mu      sync.RWMutex
}

func CreateTreeCache() *TreeCache {
	return CreateTreeCacheWithConfig(DefaultConfig())
}

func CreateTreeCacheWithConfig(config *Config) *TreeCache {
	return &TreeCache{
		config:  config,
		entries: make(map[string]*CacheEntry),
		order:   make([]string, 0),
	}
}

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

func (c *TreeCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]*CacheEntry)
	c.order = make([]string, 0)
}

func (c *TreeCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}
