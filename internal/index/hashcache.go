package index

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// hashCacheFileName is the file that stores per-file content hashes, relative
// to the index directory.
const hashCacheFileName = "content_hashes.json"

// maxHashFileSize caps the size of files read for hashing.
const maxHashFileSize = 50 << 20 // 50MB

// contentHashCache tracks SHA-256 hashes of indexed files so unchanged files
// can be skipped on re-index. It is safe for concurrent use.
type contentHashCache struct {
	path   string
	mu     sync.Mutex
	hashes map[string]string
}

// loadContentHashCache loads (or creates) the hash cache for an index directory.
// A missing or corrupt cache is treated as empty.
func loadContentHashCache(indexPath string) *contentHashCache {
	c := &contentHashCache{
		path:   filepath.Join(indexPath, hashCacheFileName),
		hashes: make(map[string]string),
	}

	info, err := os.Stat(c.path)
	if err != nil || info.Size() > maxHashFileSize {
		return c
	}
	data, err := os.ReadFile(c.path)
	if err != nil {
		return c
	}
	if err := json.Unmarshal(data, &c.hashes); err != nil {
		c.hashes = make(map[string]string)
	}
	return c
}

// hashContent returns the hex-encoded SHA-256 of content.
func hashContent(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// unchanged reports whether path's content matches the cached hash.
func (c *contentHashCache) unchanged(path string, content []byte) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	cached, ok := c.hashes[path]
	return ok && cached == hashContent(content)
}

// set records the content hash for path in memory.
func (c *contentHashCache) set(path string, content []byte) {
	c.mu.Lock()
	c.hashes[path] = hashContent(content)
	c.mu.Unlock()
}

// save persists the cache to disk atomically.
func (c *contentHashCache) save() error {
	c.mu.Lock()
	data, err := json.Marshal(c.hashes)
	c.mu.Unlock()
	if err != nil {
		return fmt.Errorf("marshal hashes: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return fmt.Errorf("create hash cache dir: %w", err)
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write hash cache: %w", err)
	}
	if err := os.Rename(tmp, c.path); err != nil {
		return fmt.Errorf("replace hash cache: %w", err)
	}
	return nil
}
