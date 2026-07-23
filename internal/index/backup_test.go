package index

import (
	"fmt"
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
	graphDB := filepath.Join(indexPath, "graph.db")
	os.WriteFile(graphDB, []byte("SQLite format 3\x00fake"), 0644)

	bm := NewBackupManager(indexPath, backupPath, 3)

	backupDir, err := bm.Backup()
	if err != nil {
		t.Fatalf("Backup() error: %v", err)
	}

	if _, err := os.Stat(backupDir); os.IsNotExist(err) {
		t.Errorf("backup dir does not exist: %s", backupDir)
	}

	data, err := os.ReadFile(filepath.Join(backupDir, "graph.db"))
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(data) != "SQLite format 3\x00fake" {
		t.Errorf("backup content mismatch: %s", string(data))
	}

	manifest, err := ReadManifest(backupDir)
	if err != nil {
		t.Fatalf("ReadManifest() error: %v", err)
	}
	if manifest == nil {
		t.Fatal("manifest is nil")
	}
	if _, ok := manifest.Components["graph.db"]; !ok {
		t.Error("manifest missing graph.db component")
	}

	os.WriteFile(graphDB, []byte("modified"), 0644)
	time.Sleep(1100 * time.Millisecond)

	err = bm.Restore(backupDir)
	if err != nil {
		t.Fatalf("Restore() error: %v", err)
	}

	data, _ = os.ReadFile(filepath.Join(indexPath, "graph.db"))
	if string(data) != "SQLite format 3\x00fake" {
		t.Errorf("restore failed, got: %s", string(data))
	}
}

func TestBackupManager_ListBackups(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	os.MkdirAll(indexPath, 0755)
	os.WriteFile(filepath.Join(indexPath, "graph.db"), []byte("data1"), 0644)

	bm := NewBackupManager(indexPath, backupPath, 3)

	bm.Backup()
	time.Sleep(1100 * time.Millisecond)

	os.WriteFile(filepath.Join(indexPath, "graph.db"), []byte("data2"), 0644)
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

	bm := NewBackupManager(indexPath, backupPath, 2)

	for i := 0; i < 5; i++ {
		os.WriteFile(filepath.Join(indexPath, "graph.db"), []byte(fmt.Sprintf("data%d", i)), 0644)
		bm.Backup()
		time.Sleep(1100 * time.Millisecond)
	}

	backups, _ := bm.ListBackups()
	if len(backups) != 2 {
		t.Errorf("expected 2 backups, got %d", len(backups))
	}
}

func TestBackupManager_DeltaDetection(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	os.MkdirAll(indexPath, 0755)
	os.WriteFile(filepath.Join(indexPath, "graph.db"), []byte("data1"), 0644)

	bm := NewBackupManager(indexPath, backupPath, 5)

	backupDir1, err := bm.Backup()
	if err != nil {
		t.Fatalf("first Backup() error: %v", err)
	}

	backupDir2, err := bm.Backup()
	if err != nil {
		t.Fatalf("second Backup() error: %v", err)
	}

	if backupDir1 != backupDir2 {
		t.Errorf("expected same backup path when nothing changed, got %s and %s", backupDir1, backupDir2)
	}

	backups, _ := bm.ListBackups()
	if len(backups) != 1 {
		t.Errorf("expected 1 backup, got %d", len(backups))
	}
}

func TestBackupManager_DeltaAfterChange(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	os.MkdirAll(indexPath, 0755)
	os.WriteFile(filepath.Join(indexPath, "graph.db"), []byte("data1"), 0644)

	bm := NewBackupManager(indexPath, backupPath, 5)

	bm.Backup()
	time.Sleep(1100 * time.Millisecond)

	os.WriteFile(filepath.Join(indexPath, "graph.db"), []byte("data2"), 0644)

	backupDir2, err := bm.Backup()
	if err != nil {
		t.Fatalf("second Backup() error: %v", err)
	}

	if backupDir2 == "" {
		t.Fatal("expected new backup after change")
	}

	backups, _ := bm.ListBackups()
	if len(backups) != 2 {
		t.Errorf("expected 2 backups, got %d", len(backups))
	}

	data, _ := os.ReadFile(filepath.Join(backupDir2, "graph.db"))
	if string(data) != "data2" {
		t.Errorf("expected backed up data to be 'data2', got %s", string(data))
	}
}

func TestBackupManager_RestoreSecurityCheck(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	os.MkdirAll(indexPath, 0755)
	bm := NewBackupManager(indexPath, backupPath, 3)

	err := bm.Restore("/tmp/evil-path")
	if err == nil {
		t.Error("expected error for path outside backup dir")
	}
}

func TestBackupManager_RestorePreservesComponents(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	os.MkdirAll(indexPath, 0755)
	os.WriteFile(filepath.Join(indexPath, "graph.db"), []byte("SQLite format 3\x00graph-data"), 0644)
	os.WriteFile(filepath.Join(indexPath, "vector"), []byte("vector-data"), 0644)
	os.MkdirAll(filepath.Join(indexPath, "bm25"), 0755)
	os.WriteFile(filepath.Join(indexPath, "bm25", "index_meta"), []byte("bm25-data"), 0644)

	bm := NewBackupManager(indexPath, backupPath, 3)
	backupDir, err := bm.Backup()
	if err != nil {
		t.Fatalf("Backup() error: %v", err)
	}

	os.RemoveAll(indexPath)

	err = bm.Restore(backupDir)
	if err != nil {
		t.Fatalf("Restore() error: %v", err)
	}

	for _, name := range []string{"graph.db", "vector"} {
		data, err := os.ReadFile(filepath.Join(indexPath, name))
		if err != nil {
			t.Errorf("component %s not restored: %v", name, err)
		}
		if len(data) == 0 {
			t.Errorf("component %s is empty", name)
		}
	}

	data, _ := os.ReadFile(filepath.Join(indexPath, "graph.db"))
	if string(data) != "SQLite format 3\x00graph-data" {
		t.Errorf("graph.db content mismatch after restore: %s", string(data))
	}

	if _, err := os.Stat(filepath.Join(indexPath, "bm25", "index_meta")); err != nil {
		t.Errorf("bm25 directory not restored: %v", err)
	}
}
