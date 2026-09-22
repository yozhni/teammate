package index

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// PrepareReadIndex returns the index path a reader (search/graph/status/query/
// check) should open. When a writer holds the index lock, the index directory
// is copied to a temporary sibling location so the reader can open its own
// Bolt handle without a lock conflict. The returned cleanup removes the
// temporary copy and must always be called.
//
// When the index is not locked, the live path is returned and cleanup is a no-op.
func PrepareReadIndex(indexPath string) (string, func(), error) {
	if !IsIndexLocked(indexPath) {
		return indexPath, func() {}, nil
	}

	tmpDir, err := os.MkdirTemp(filepath.Dir(indexPath), filepath.Base(indexPath)+"_read_tmp_")
	if err != nil {
		return "", nil, fmt.Errorf("create temp index dir: %w", err)
	}
	if err := copyDir(indexPath, tmpDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", nil, fmt.Errorf("copy index for read: %w", err)
	}
	return tmpDir, func() { _ = os.RemoveAll(tmpDir) }, nil
}

// copyDir recursively copies src into dst, preserving file permissions.
func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

// copyFile copies a single file from src to dst with the given permissions.
func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() //nolint:errcheck // read-only, best-effort close

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close() //nolint:errcheck // already returning a copy error
		return err
	}
	return out.Close()
}
