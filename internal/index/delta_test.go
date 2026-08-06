package index

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDeltaDetector_CanSkipBackup(t *testing.T) {
	tmpDir := t.TempDir()
	indexDir := filepath.Join(tmpDir, "index")
	backupDir := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(indexDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}

	// No backups yet
	dd := CreateDeltaDetector(indexDir, backupDir, "1.0")
	if dd.CanSkipBackup() {
		t.Error("CanSkipBackup() should be false when no backups exist")
	}
}

func TestDeltaDetector_ComponentChanged(t *testing.T) {
	tmpDir := t.TempDir()
	indexDir := filepath.Join(tmpDir, "index")
	backupDir := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(indexDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}

	dd := CreateDeltaDetector(indexDir, backupDir, "1.0")

	// No backup yet - should always report changed
	info := ComponentInfo{
		MTime: time.Now(),
		Size:  100,
	}
	if !dd.ComponentChanged("test", info, "") {
		t.Error("ComponentChanged() should be true when latest is empty")
	}
}

func TestDeltaDetector_ListBackups(t *testing.T) {
	tmpDir := t.TempDir()
	backupDir := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Create some backup directories
	dirs := []string{"20240101-120000", "20240102-120000", "20240103-120000"}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(backupDir, d), 0755); err != nil {
			t.Fatal(err)
		}
	}

	dd := CreateDeltaDetector(tmpDir, backupDir, "1.0")
	backups, err := dd.ListBackups()
	if err != nil {
		t.Fatalf("ListBackups() error: %v", err)
	}
	if len(backups) != 3 {
		t.Errorf("got %d backups, want 3", len(backups))
	}

	// Should be sorted newest first (reverse alphabetical)
	if backups[0] != "20240103-120000" {
		t.Errorf("first backup = %s, want 20240103-120000", backups[0])
	}
}

func TestDeltaDetector_LatestBackup(t *testing.T) {
	tmpDir := t.TempDir()
	backupDir := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Create a backup
	backup := filepath.Join(backupDir, "20240101-120000")
	if err := os.MkdirAll(backup, 0755); err != nil {
		t.Fatal(err)
	}

	dd := CreateDeltaDetector(tmpDir, backupDir, "1.0")
	latest, err := dd.LatestBackup()
	if err != nil {
		t.Fatalf("LatestBackup() error: %v", err)
	}
	if latest != backup {
		t.Errorf("got %s, want %s", latest, backup)
	}
}
