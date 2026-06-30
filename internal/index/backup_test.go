package index

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupManager_BackupAndRestore(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	os.MkdirAll(indexPath, 0755)
	os.WriteFile(filepath.Join(indexPath, "test.go"), []byte("package main"), 0644)

	bm := NewBackupManager(indexPath, backupPath, 3)

	backupDir, err := bm.Backup()
	if err != nil {
		t.Fatalf("Backup() error: %v", err)
	}

	if _, err := os.Stat(backupDir); os.IsNotExist(err) {
		t.Errorf("backup dir does not exist: %s", backupDir)
	}

	data, err := os.ReadFile(filepath.Join(backupDir, "test.go"))
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(data) != "package main" {
		t.Errorf("backup content mismatch: %s", string(data))
	}

	os.WriteFile(filepath.Join(indexPath, "test.go"), []byte("modified"), 0644)

	err = bm.Restore(backupDir)
	if err != nil {
		t.Fatalf("Restore() error: %v", err)
	}

	data, _ = os.ReadFile(filepath.Join(indexPath, "test.go"))
	if string(data) != "package main" {
		t.Errorf("restore failed, got: %s", string(data))
	}
}

func TestBackupManager_ListBackups(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	os.MkdirAll(indexPath, 0755)
	os.WriteFile(filepath.Join(indexPath, "test.go"), []byte("package main"), 0644)

	bm := NewBackupManager(indexPath, backupPath, 3)

	bm.Backup()
	time.Sleep(1100 * time.Millisecond)
	bm.Backup()

	backups, err := bm.ListBackups()
	if err != nil {
		t.Fatalf("ListBackups() error: %v", err)
	}

	if len(backups) != 2 {
		t.Errorf("expected 2 backups, got %d", len(backups))
	}
}

func TestBackupManager_Cleanup(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	os.MkdirAll(indexPath, 0755)
	os.WriteFile(filepath.Join(indexPath, "test.go"), []byte("package main"), 0644)

	bm := NewBackupManager(indexPath, backupPath, 2)

	for i := 0; i < 5; i++ {
		bm.Backup()
		time.Sleep(1100 * time.Millisecond)
	}

	backups, _ := bm.ListBackups()
	if len(backups) > 2 {
		t.Errorf("expected max 2 backups, got %d", len(backups))
	}
}
