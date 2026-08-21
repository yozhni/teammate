package index

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/yozhni/teammate/internal/docs"
)

// DocCollector collects documentation chunks from a project.
type DocCollector struct {
	excludeDirs []string
	maxFileSize int
	extMap      map[string][]docs.DataCollector
	collectors  []docs.DataCollector
	docExts     map[string]bool
}

// CreateDocCollector creates a DocCollector with all registered collectors.
func CreateDocCollector(excludeDirs []string, maxFileSize int) *DocCollector {
	allCollectors := docs.All()
	extMap := make(map[string][]docs.DataCollector)
	docExts := make(map[string]bool)

	for _, c := range allCollectors {
		for _, ext := range c.Extensions() {
			extMap[ext] = append(extMap[ext], c)
			docExts[ext] = true
		}
	}

	return &DocCollector{
		excludeDirs: excludeDirs,
		maxFileSize: maxFileSize,
		extMap:      extMap,
		collectors:  allCollectors,
		docExts:     docExts,
	}
}

// DocExtensions returns the set of file extensions handled by doc collectors.
// Used by FileCollector to avoid double-indexing files as both source and doc.
func (dc *DocCollector) DocExtensions() []string {
	exts := make([]string, 0, len(dc.docExts))
	for ext := range dc.docExts {
		exts = append(exts, ext)
	}
	return exts
}

// CollectDocs walks root and returns doc chunks from matching files.
func (dc *DocCollector) CollectDocs(root string) []docs.DocChunk {
	var allChunks []docs.DocChunk

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if IsPathExcluded(root, path, dc.excludeDirs) {
			return nil
		}
		if info.Size() > int64(dc.maxFileSize) {
			return nil
		}

		collectors := dc.findCollectors(path)
		if len(collectors) == 0 {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		chunks := dc.collectFromFile(root, path, content, collectors)
		allChunks = append(allChunks, chunks...)
		return nil
	})

	if err != nil {
		return nil
	}

	return allChunks
}

// findCollectors returns collectors that handle the given file.
func (dc *DocCollector) findCollectors(path string) []docs.DataCollector {
	base := filepath.Base(path)
	ext := filepath.Ext(path)
	var collectors []docs.DataCollector

	collectors = dc.addByLookup(collectors, base)
	if ext != "" {
		collectors = dc.addByLookup(collectors, ext)
	}
	collectors = dc.addByContains(collectors, base)

	return collectors
}

// addByLookup appends collectors found by exact key match in extMap, deduplicating.
func (dc *DocCollector) addByLookup(collectors []docs.DataCollector, key string) []docs.DataCollector {
	cs, ok := dc.extMap[key]
	if !ok {
		return collectors
	}
	for _, c := range cs {
		if !dc.collectorAlreadyAdded(collectors, c) {
			collectors = append(collectors, c)
		}
	}
	return collectors
}

// addByContains appends collectors whose extension pattern is contained in the filename, deduplicating.
func (dc *DocCollector) addByContains(collectors []docs.DataCollector, base string) []docs.DataCollector {
	for _, c := range dc.collectors {
		if dc.matchesCollector(base, c) && !dc.collectorAlreadyAdded(collectors, c) {
			collectors = append(collectors, c)
		}
	}
	return collectors
}

// matchesCollector checks if filename matches any extension pattern of a collector.
func (dc *DocCollector) matchesCollector(base string, c docs.DataCollector) bool {
	for _, pattern := range c.Extensions() {
		if !strings.Contains(pattern, ".") && base == pattern {
			return true
		}
		if strings.Contains(base, pattern) {
			return true
		}
	}
	return false
}

// collectorAlreadyAdded checks if a collector with the given name is already in the list.
func (dc *DocCollector) collectorAlreadyAdded(collectors []docs.DataCollector, c docs.DataCollector) bool {
	for _, existing := range collectors {
		if existing.Name() == c.Name() {
			return true
		}
	}
	return false
}

// collectFromFile reads a file and collects doc chunks from all matching collectors.
func (dc *DocCollector) collectFromFile(root, path string, content []byte, collectors []docs.DataCollector) []docs.DocChunk {
	relPath, err := filepath.Rel(root, path)
	if err != nil {
		relPath = path
	}
	var chunks []docs.DocChunk
	for _, c := range collectors {
		fileChunks, err := c.Collect(relPath, content)
		if err != nil {
			continue
		}
		chunks = append(chunks, fileChunks...)
	}
	return chunks
}
