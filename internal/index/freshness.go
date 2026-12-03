package index

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// Freshness describes whether an index exists and whether it is newer than the
// source files it indexes.
//
// The comparison is by modification time: IndexedAt is the mtime of the index
// vector artifact, NewestSrc is the newest mtime among the source files the
// indexer would collect. A checkout that rewrites mtimes reports stale, and a
// restored backup can report fresh; the result is a warning, not a guarantee.
type Freshness struct {
	Exists      bool      `json:"exists"`
	IndexPath   string    `json:"index_path"`
	IndexedAt   time.Time `json:"indexed_at,omitzero"`
	NewestSrc   time.Time `json:"newest_source,omitzero"`
	SourceFiles int       `json:"source_files"`
	Stale       bool      `json:"stale"`
}

// indexArtifact returns the index marker file, the vector store, which
// `teammate index` writes last and `teammate serve` only reads.
func indexArtifact(indexPath string) (os.FileInfo, error) {
	return os.Stat(filepath.Join(indexPath, "vector"))
}

// IndexExists reports whether indexPath holds an index. The marker is the
// vector store, the same artifact `teammate status` has always checked.
func IndexExists(indexPath string) bool {
	_, err := indexArtifact(indexPath)
	return err == nil
}

// CheckFreshness compares the index artifacts with the source files the
// indexer would collect for root.
func CheckFreshness(cfg *config.Config, root string) (Freshness, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Freshness{}, fmt.Errorf("resolve root: %w", err)
	}

	fresh := Freshness{IndexPath: filepath.Join(absRoot, cfg.Indexing.IndexPath)}

	info, err := indexArtifact(fresh.IndexPath)
	switch {
	case err == nil:
		fresh.Exists = true
		fresh.IndexedAt = info.ModTime()
	case errors.Is(err, os.ErrNotExist):
		fresh.Exists = false
	default:
		return Freshness{}, fmt.Errorf("stat index artifact: %w", err)
	}

	docCollector := CreateDocCollector(cfg.Indexing.ExcludeDirs, cfg.Parser.MaxFileSize)
	files, err := createFileCollector(cfg, docCollector).CollectFiles(absRoot)
	if err != nil {
		return Freshness{}, fmt.Errorf("collect source files: %w", err)
	}
	files = filterTestFiles(cfg)(files)

	fresh.SourceFiles = len(files)
	fresh.NewestSrc = newestFileModTime(files)
	fresh.Stale = fresh.Exists && fresh.NewestSrc.After(fresh.IndexedAt)
	return fresh, nil
}

// newestFileModTime returns the newest modification time among files, or the
// zero time when the list is empty. A file that disappeared between collection
// and stat is skipped: the tree was moving under us, and the next check will
// see the new state.
func newestFileModTime(files []string) time.Time {
	var newest time.Time
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	return newest
}
