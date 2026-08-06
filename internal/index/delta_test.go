package index

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDeltaDetector_CanSkipBackup(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index")
	backupPath := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupPath, 0755); err != nil {
		t.Fatal(err)
	}

	dd := NewDeltaDetector(indexPath, backupPath, "0.0.1")

	// No backups exist
	if dd.CanSkipBackup("") {
		t.Error("expected false for empty backup")
	}

	// Create a backup manifest
	backupDir := filepath.Join(backupPath, "20260101-120000")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := &BackupManifest{
		Version:    "0.0.1",
		Timestamp:  time.Now(),
		Components: make(map[string]ComponentInfo),
	}
	if err := WriteManifest(backupDir, manifest); err != nil {
		t.Fatal(err)
	}

	// Can skip with matching version
	if !dd.CanSkipBackup(backupDir) {
		t.Error("expected true for matching version")
	}

	// Cannot skip with different version
	manifest.Version = "0.0.2"
	if err := WriteManifest(backupDir, manifest); err != nil {
		t.Fatal(err)
	}

	if dd.CanSkipBackup(backupDir) {
		t.Error("expected false for different version")
	}
}

func TestDeltaDetector_NeedsBackup(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index")
	backupPath := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupPath, 0755); err != nil {
		t.Fatal(err)
	}

	dd := NewDeltaDetector(indexPath, backupPath, "0.0.1")

	// No backups exist, needs backup
	needs, err := dd.NeedsBackup()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !needs {
		t.Error("expected true when no backups exist")
	}

	// Create a component file
	componentPath := filepath.Join(indexPath, "vector")
	if err := os.WriteFile(componentPath, []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create a backup with the component
	backupDir := filepath.Join(backupPath, "20260101-120000")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := &BackupManifest{
		Version:   "0.0.1",
		Timestamp: time.Now(),
		Components: map[string]ComponentInfo{
			"vector": {
				MTime:    time.Now().Add(-1 * time.Hour), // older than file
				Size:     4,
				BackedUp: true,
			},
		},
	}
	if err := WriteManifest(backupDir, manifest); err != nil {
		t.Fatal(err)
	}

	// Needs backup because component changed
	needs, err = dd.NeedsBackup()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !needs {
		t.Error("expected true when component changed")
	}
}

func TestDeltaDetector_ComponentChanged(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index")
	backupPath := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupPath, 0755); err != nil {
		t.Fatal(err)
	}

	dd := NewDeltaDetector(indexPath, backupPath, "0.0.1")

	// No backup, always changed
	info := ComponentInfo{MTime: time.Now(), Size: 100}
	if !dd.ComponentChanged("vector", info, "") {
		t.Error("expected true when no backup")
	}

	// Create backup
	backupDir := filepath.Join(backupPath, "20260101-120000")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := &BackupManifest{
		Version:   "0.0.1",
		Timestamp: time.Now(),
		Components: map[string]ComponentInfo{
			"vector": {
				MTime:    info.MTime,
				Size:     100,
				BackedUp: true,
			},
		},
	}
	if err := WriteManifest(backupDir, manifest); err != nil {
		t.Fatal(err)
	}

	// Same component, not changed
	if dd.ComponentChanged("vector", info, backupDir) {
		t.Error("expected false when component unchanged")
	}

	// Different size, changed
	newInfo := ComponentInfo{MTime: info.MTime, Size: 200}
	if !dd.ComponentChanged("vector", newInfo, backupDir) {
		t.Error("expected true when size changed")
	}

	// Different time, changed
	newInfo2 := ComponentInfo{MTime: time.Now(), Size: 100}
	if !dd.ComponentChanged("vector", newInfo2, backupDir) {
		t.Error("expected true when time changed")
	}
}

func TestDeltaDetector_LatestBackup(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index")
	backupPath := filepath.Join(tmpDir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupPath, 0755); err != nil {
		t.Fatal(err)
	}

	dd := NewDeltaDetector(indexPath, backupPath, "0.0.1")

	// No backups
	_, err := dd.LatestBackup()
	if err != ErrNoBackups {
		t.Errorf("expected ErrNoBackups, got %v", err)
	}

	// Create backups
	backup1 := filepath.Join(backupPath, "20260101-120000")
	backup2 := filepath.Join(backupPath, "20260102-120000")
	if err := os.MkdirAll(backup1, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backup2, 0755); err != nil {
		t.Fatal(err)
	}

	// Latest should be the newest
	latest, err := dd.LatestBackup()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if latest != backup2 {
		t.Errorf("got %s, want %s", latest, backup2)
	}
}

func TestSortStringsReverse(t *testing.T) {
	tests := []struct {
		input    []string
		expected []string
	}{
		{[]string{"a", "c", "b"}, []string{"c", "b", "a"}},
		{[]string{"1", "2", "3"}, []string{"3", "2", "1"}},
		{[]string{}, []string{}},
	}

	for _, tt := range tests {
		sortStringsReverse(tt.input)
		if len(tt.input) != len(tt.expected) {
			t.Errorf("got %d elements, want %d", len(tt.input), len(tt.expected))
			continue
		}
		for i := range tt.input {
			if tt.input[i] != tt.expected[i] {
				t.Errorf("got %s at %d, want %s", tt.input[i], i, tt.expected[i])
			}
		}
	}
}
