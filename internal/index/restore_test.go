package index

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreManager_Restore(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index")
	backupPath := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupPath, 0755); err != nil {
		t.Fatal(err)
	}

	// Create original index files
	if err := os.WriteFile(filepath.Join(indexPath, "vector"), []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(indexPath, "bm25"), []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create backup
	backupDir := filepath.Join(backupPath, "20260101-120000")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, "vector"), []byte("backup"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, "bm25"), []byte("backup"), 0644); err != nil {
		t.Fatal(err)
	}

	rm := CreateRestoreManager(indexPath, 0)

	// Restore from backup
	err := rm.Restore(backupDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify restoration
	content, err := os.ReadFile(filepath.Join(indexPath, "vector"))
	if err != nil {
		t.Fatalf("failed to read restored file: %v", err)
	}
	if string(content) != "backup" {
		t.Errorf("got %s, want backup", string(content))
	}
}

func TestRestoreManager_RestoreInvalidPath(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index")
	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}

	rm := CreateRestoreManager(indexPath, 0)

	// Try to restore from non-existent path
	err := rm.Restore("/nonexistent/path")
	if err == nil {
		t.Error("expected error for non-existent path")
	}
}

func TestRestoreManager_RestoreOutsideAllowedDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index")
	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}

	rm := CreateRestoreManager(indexPath, 0)

	// Try to restore from outside allowed directory
	err := rm.Restore("/etc/passwd")
	if err == nil {
		t.Error("expected error for path outside allowed directory")
	}
}

func TestRestoreManager_ValidateBackup(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index")
	backupPath := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupPath, 0755); err != nil {
		t.Fatal(err)
	}

	rm := CreateRestoreManager(indexPath, 0)

	// Create valid backup
	backupDir := filepath.Join(backupPath, "20260101-120000")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, "vector"), []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, "bm25"), []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}

	// Validate should pass (no graph.db to validate)
	err := rm.ValidateBackup(backupDir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Validate non-existent backup
	err = rm.ValidateBackup("/nonexistent/path")
	if err == nil {
		t.Error("expected error for non-existent backup")
	}
}
