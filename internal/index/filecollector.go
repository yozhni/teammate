package index

import (
	"os"
	"path/filepath"
	"strings"
)

// FileCollector walks directories and collects source files.
type FileCollector struct {
	excludeDirs []string
	extensions  map[string]bool
}

// CreateFileCollector creates a FileCollector with the given filters.
func CreateFileCollector(excludeDirs []string, extensions []string) *FileCollector {
	extMap := make(map[string]bool)
	for _, ext := range extensions {
		extMap[ext] = true
	}
	return &FileCollector{
		excludeDirs: excludeDirs,
		extensions:  extMap,
	}
}

// CollectFiles walks root and returns paths to source files.
func (fc *FileCollector) CollectFiles(root string) ([]string, error) {
	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if fc.isExcluded(path) {
			return nil
		}
		if fc.IsSourceFile(path) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// IsSourceFile returns true if path has a supported extension.
func (fc *FileCollector) IsSourceFile(path string) bool {
	ext := filepath.Ext(path)
	return fc.extensions[ext]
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

// IsExcluded checks if path is in an excluded directory.
func (fc *FileCollector) IsExcluded(path string) bool {
	return fc.isExcluded(path)
}

// isTestFile returns true if the path is a test file.
func isTestFile(path string) bool {
	base := filepath.Base(path)
	return strings.HasSuffix(base, "_test.go") ||
		strings.HasSuffix(base, "_test.py") ||
		strings.HasSuffix(base, ".test.js") ||
		strings.HasSuffix(base, ".test.ts") ||
		strings.HasSuffix(base, "_test.rs") ||
		strings.HasSuffix(base, "Test.java")
}
