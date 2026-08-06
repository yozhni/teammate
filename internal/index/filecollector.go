package index

import (
	"os"
	"path/filepath"
	"strings"
)

// FileCollector walks directories and collects files matching filter criteria.
type FileCollector struct {
	excludeDirs  []string
	includeTests bool
	extensions   map[string]bool
}

// FileFilter defines criteria for file collection.
type FileFilter struct {
	ExcludeDirs  []string
	IncludeTests bool
	Extensions   []string
}

// NewFileCollector creates a FileCollector with the given filter.
func NewFileCollector(filter FileFilter) *FileCollector {
	extMap := make(map[string]bool)
	for _, ext := range filter.Extensions {
		extMap[ext] = true
	}
	return &FileCollector{
		excludeDirs:  filter.ExcludeDirs,
		includeTests: filter.IncludeTests,
		extensions:   extMap,
	}
}

// Collect walks root and returns paths matching the filter.
func (fc *FileCollector) Collect(root string) ([]string, error) {
	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if fc.isExcluded(path) {
			return nil
		}
		if !fc.includeTests && isTestFile(path) {
			return nil
		}
		if fc.isSourceFile(path) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// isExcluded checks if path is in an excluded directory.
func (fc *FileCollector) isExcluded(path string) bool {
	for _, exclude := range fc.excludeDirs {
		if strings.Contains(path, exclude) {
			return true
		}
	}
	return false
}

// isSourceFile checks if path has a supported extension.
func (fc *FileCollector) isSourceFile(path string) bool {
	ext := filepath.Ext(path)
	return fc.extensions[ext]
}

// isTestFile returns true if the path is a test file for any supported language.
func isTestFile(path string) bool {
	base := filepath.Base(path)
	return strings.HasSuffix(base, "_test.go") ||
		strings.HasSuffix(base, "_test.py") ||
		strings.HasSuffix(base, ".test.js") ||
		strings.HasSuffix(base, ".test.ts") ||
		strings.HasSuffix(base, "_test.rs") ||
		strings.HasSuffix(base, "Test.java")
}
