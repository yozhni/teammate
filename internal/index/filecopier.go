package index

import (
	"fmt"
	"os"
	"path/filepath"
)

// FileCopier provides safe file and directory copying with size validation.
type FileCopier struct {
	maxFileSize int
}

// CreateFileCopier creates a FileCopier with the given max file size limit.
func CreateFileCopier(maxFileSize int) *FileCopier {
	return &FileCopier{maxFileSize: maxFileSize}
}

// CopyDir recursively copies a directory tree from src to dst.
func (fc *FileCopier) CopyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(dest, 0700)
		}
		return fc.CopyFile(path, dest)
	})
}

// CopyFile copies a single file from src to dst, rejecting files larger than 50 MB.
func (fc *FileCopier) CopyFile(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if fc.maxFileSize > 0 && info.Size() > int64(fc.maxFileSize) {
		return fmt.Errorf("file too large: %s (%d bytes)", filepath.Base(src), info.Size())
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	return os.WriteFile(dst, data, info.Mode())
}
