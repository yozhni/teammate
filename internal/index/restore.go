package index

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RestoreManager handles atomic index restoration.
type RestoreManager struct {
	copier    *FileCopier
	validator *SQLiteValidator
	indexPath string
}

// CreateRestoreManager creates a RestoreManager.
func CreateRestoreManager(indexPath string, maxFileSize int) *RestoreManager {
	return &RestoreManager{
		copier:    CreateFileCopier(maxFileSize),
		validator: &SQLiteValidator{},
		indexPath: indexPath,
	}
}

// Restore replaces the current index with a validated backup from the given directory.
func (rm *RestoreManager) Restore(backupDir string) error {
	cleanBackup, err := filepath.Abs(backupDir)
	if err != nil {
		return fmt.Errorf("invalid backup path")
	}
	cleanBackup = filepath.Clean(cleanBackup)

	absIndexPath, err := filepath.Abs(filepath.Dir(rm.indexPath))
	if err != nil {
		return fmt.Errorf("invalid index root")
	}

	// Security check: ensure backup is within allowed directory
	if !strings.HasPrefix(cleanBackup, filepath.Clean(absIndexPath)+string(filepath.Separator)) &&
		cleanBackup != filepath.Clean(absIndexPath) {
		return fmt.Errorf("backup path outside allowed directory")
	}

	if _, err := os.Stat(cleanBackup); os.IsNotExist(err) {
		return fmt.Errorf("backup does not exist")
	}

	// Create temp directory for atomic restore
	tempDir := cleanBackup + ".restore-tmp"
	os.RemoveAll(tempDir)

	if err := rm.copier.CopyDir(cleanBackup, tempDir); err != nil {
		os.RemoveAll(tempDir)
		return fmt.Errorf("copy to temp: %w", err)
	}

	// Validate the backup
	if err := rm.validator.ValidateGraphDB(tempDir); err != nil {
		os.RemoveAll(tempDir)
		return fmt.Errorf("validate restore: %w", err)
	}

	// Atomic replace
	if err := os.RemoveAll(rm.indexPath); err != nil {
		os.RemoveAll(tempDir)
		return fmt.Errorf("remove index: %w", err)
	}

	if err := os.Rename(tempDir, rm.indexPath); err != nil {
		return fmt.Errorf("move restored index: %w", err)
	}

	return nil
}

// ValidateBackup checks if a backup directory is valid for restoration.
func (rm *RestoreManager) ValidateBackup(backupDir string) error {
	cleanBackup, err := filepath.Abs(backupDir)
	if err != nil {
		return fmt.Errorf("invalid backup path")
	}
	cleanBackup = filepath.Clean(cleanBackup)

	if _, err := os.Stat(cleanBackup); os.IsNotExist(err) {
		return fmt.Errorf("backup does not exist")
	}

	return rm.validator.ValidateGraphDB(cleanBackup)
}
