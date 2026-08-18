package index

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/odvcencio/gotreesitter/grammars"
)

// sourceExtensions is built from grammars.AllLanguages() at init time
// so it auto-updates when gotreesitter is updated with new languages.
var sourceExtensions map[string]bool

func init() {
	sourceExtensions = make(map[string]bool)
	for _, lang := range grammars.AllLanguages() {
		for _, ext := range lang.Extensions {
			sourceExtensions[ext] = true
		}
	}
}

// FileCollector walks directories and collects source files.
type FileCollector struct {
	excludeDirs []string
	excludeExts map[string]bool
}

// CreateFileCollector creates a FileCollector with the given exclude directories and extensions.
func CreateFileCollector(excludeDirs []string, excludeExts []string) *FileCollector {
	extSet := make(map[string]bool, len(excludeExts))
	for _, ext := range excludeExts {
		extSet[ext] = true
	}
	return &FileCollector{
		excludeDirs: excludeDirs,
		excludeExts: extSet,
	}
}

// CollectFiles walks root and returns paths to source files.
func (fc *FileCollector) CollectFiles(root string) ([]string, error) {
	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if IsPathExcluded(root, path, fc.excludeDirs) {
			return nil
		}
		if fc.IsSourceFile(path) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// IsSourceFile returns true if the file has a source code extension
// and is not in the exclude list.
func (fc *FileCollector) IsSourceFile(path string) bool {
	ext := filepath.Ext(path)
	return sourceExtensions[ext] && !fc.excludeExts[ext]
}

// IsExcluded checks if path is in an excluded directory.
func (fc *FileCollector) IsExcluded(root, path string) bool {
	return IsPathExcluded(root, path, fc.excludeDirs)
}

// IsPathExcluded checks if path is in an excluded directory.
// It checks the path relative to root so that test cache directories
// (e.g., tests/testdata/cobra/) are not falsely excluded.
func IsPathExcluded(root, path string, excludeDirs []string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	for _, exclude := range excludeDirs {
		if strings.Contains(rel, exclude) {
			return true
		}
	}
	return false
}
