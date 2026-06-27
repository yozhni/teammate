package parser

import (
	"os"
	"sync"
	"time"

	gts "github.com/odvcencio/gotreesitter"
)

type CacheEntry struct {
	Tree    *gts.Tree
	Source  []byte
	Mtime   time.Time
}

type TreeCache struct {
	parser  *Parser
	config  *Config
	entries map[string]*CacheEntry
	mu      sync.RWMutex
}

func NewTreeCache(parser *Parser) *TreeCache {
	return NewTreeCacheWithConfig(parser, DefaultConfig())
}

func NewTreeCacheWithConfig(parser *Parser, config *Config) *TreeCache {
	return &TreeCache{
		parser:  parser,
		config:  config,
		entries: make(map[string]*CacheEntry),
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
}

func (c *TreeCache) ParseFile(path string) (*gts.Tree, []byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}

	oldTree, _, ok := c.Get(path)
	if ok && len(src) > c.config.IncrementalThreshold {
		tree, err := c.parser.ParseIncremental(oldTree, src)
		if err != nil {
			return nil, nil, err
		}
		c.Put(path, tree, src)
		return tree, src, nil
	}

	tree, err := c.parser.Parse(src)
	if err != nil {
		return nil, nil, err
	}

	c.Put(path, tree, src)
	return tree, src, nil
}

func (c *TreeCache) Invalidate(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, path)
}

func (c *TreeCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]*CacheEntry)
}

func (c *TreeCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}
