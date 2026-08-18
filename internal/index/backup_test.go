package index

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/graph"
)

func TestBackupManager_BackupAndRestore(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	graphDB := filepath.Join(indexPath, "graph.db")
	store, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatalf("CreateStore() error: %v", err)
	}
	if _, err := store.UpsertNode(&graph.Node{Name: "test", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Logf("cleanup: close store: %v", err)
	}

	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	backupDir, err := bm.Backup()
	if err != nil {
		t.Fatalf("Backup() error: %v", err)
	}

	if _, err := os.Stat(backupDir); os.IsNotExist(err) {
		t.Errorf("backup dir does not exist: %s", backupDir)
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

	os.Remove(graphDB)
	store2, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store2.UpsertNode(&graph.Node{Name: "modified", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store2.Close(); err != nil {
		t.Logf("cleanup: close store2: %v", err)
	}
	time.Sleep(1100 * time.Millisecond)

	err = bm.Restore(backupDir)
	if err != nil {
		t.Fatalf("Restore() error: %v", err)
	}

	store3, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatalf("restore: CreateStore() error: %v", err)
	}
	defer store3.Close() //nolint:errcheck
	nodes, err := store3.FindNodesByName("test")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Errorf("expected 1 node 'test' after restore, got %d", len(nodes))
	}
}

func TestBackupManager_ListBackups(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	graphDB := filepath.Join(indexPath, "graph.db")
	store, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&graph.Node{Name: "v1", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Logf("cleanup: close store: %v", err)
	}

	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	if _, err := bm.Backup(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)

	os.Remove(graphDB)
	store2, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store2.UpsertNode(&graph.Node{Name: "v2", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store2.Close(); err != nil {
		t.Logf("cleanup: close store2: %v", err)
	}
	if _, err := bm.Backup(); err != nil {
		t.Fatal(err)
	}

	backups, err := bm.ListBackups()
	if err != nil {
		t.Fatalf("ListBackups() error: %v", err)
	}

	if len(backups) != 1 {
		t.Errorf("expected 1 backup (max=1), got %d", len(backups))
	}
}

func TestBackupManager_Cleanup(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}

	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	for i := 0; i < 5; i++ {
		graphDB := filepath.Join(indexPath, "graph.db")
		os.Remove(graphDB)
		store, err := graph.CreateStore(graphDB)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.UpsertNode(&graph.Node{Name: fmt.Sprintf("v%d", i), Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
			t.Fatal(err)
		}
		if err := store.Close(); err != nil {
			t.Logf("cleanup: close store: %v", err)
		}
		if _, err := bm.Backup(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(1100 * time.Millisecond)
	}

	backups, err := bm.ListBackups()
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Errorf("expected 1 backup (max=1), got %d", len(backups))
	}
}

func TestBackupManager_DeltaDetection(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	graphDB := filepath.Join(indexPath, "graph.db")
	store, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&graph.Node{Name: "test", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Logf("cleanup: close store: %v", err)
	}

	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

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

	backups, err := bm.ListBackups()
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Errorf("expected 1 backup, got %d", len(backups))
	}
}

func TestBackupManager_DeltaAfterChange(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	graphDB := filepath.Join(indexPath, "graph.db")
	store, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&graph.Node{Name: "v1", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Logf("cleanup: close store: %v", err)
	}

	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	if _, err := bm.Backup(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)

	os.Remove(graphDB)
	store2, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store2.UpsertNode(&graph.Node{Name: "v2", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store2.Close(); err != nil {
		t.Logf("cleanup: close store2: %v", err)
	}

	backupDir2, err := bm.Backup()
	if err != nil {
		t.Fatalf("second Backup() error: %v", err)
	}

	if backupDir2 == "" {
		t.Fatal("expected new backup after change")
	}

	store3, err := graph.CreateStore(filepath.Join(backupDir2, "graph.db"))
	if err != nil {
		t.Fatalf("read backup graph.db: %v", err)
	}
	defer store3.Close() //nolint:errcheck
	nodes, err := store3.FindNodesByName("v2")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Errorf("expected backed up node 'v2', got %d nodes", len(nodes))
	}
}

func TestBackupManager_RestoreSecurityCheck(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	err := bm.Restore("/tmp/evil-path")
	if err == nil {
		t.Error("expected error for path outside backup dir")
	}
}

func TestBackupManager_RestorePreservesComponents(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	graphDB := filepath.Join(indexPath, "graph.db")
	store, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&graph.Node{Name: "original", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Logf("cleanup: close store: %v", err)
	}
	if err := os.WriteFile(filepath.Join(indexPath, "vector"), []byte("vector-data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(indexPath, "bm25"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(indexPath, "bm25", "index_meta"), []byte("bm25-data"), 0644); err != nil {
		t.Fatal(err)
	}

	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)
	backupDir, err := bm.Backup()
	if err != nil {
		t.Fatalf("Backup() error: %v", err)
	}

	os.RemoveAll(indexPath)

	err = bm.Restore(backupDir)
	if err != nil {
		t.Fatalf("Restore() error: %v", err)
	}

	store2, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatalf("restored graph.db not queryable: %v", err)
	}
	defer store2.Close() //nolint:errcheck
	nodes, err := store2.FindNodesByName("original")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Errorf("expected 1 node 'original' after restore, got %d", len(nodes))
	}

	vectorData, err := os.ReadFile(filepath.Join(indexPath, "vector"))
	if err != nil {
		t.Errorf("vector not restored: %v", err)
	}
	if string(vectorData) != "vector-data" {
		t.Errorf("vector content mismatch: %s", string(vectorData))
	}

	if _, err := os.Stat(filepath.Join(indexPath, "bm25", "index_meta")); err != nil {
		t.Errorf("bm25 directory not restored: %v", err)
	}
}

func TestBackupManager_LatestBackup_NoBackups(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	_, err := bm.LatestBackup()
	if err == nil {
		t.Error("expected error when no backups exist")
	}
}

func TestBackupManager_ListBackups_Empty(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	backups, err := bm.ListBackups()
	if err != nil {
		t.Fatalf("ListBackups() error: %v", err)
	}
	if len(backups) != 0 {
		t.Errorf("expected 0 backups, got %d", len(backups))
	}
}

func TestBackupManager_BackupWithNoManifest(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	graphDB := filepath.Join(indexPath, "graph.db")
	store, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&graph.Node{Name: "test", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Logf("cleanup: close store: %v", err)
	}

	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	// Create an old backup WITHOUT manifest.json
	oldBackup := filepath.Join(backupPath, "20260101-000000")
	if err := os.MkdirAll(oldBackup, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldBackup, "graph.db"), []byte("old-data"), 0644); err != nil {
		t.Fatal(err)
	}

	// Backup should NOT panic, should create new backup
	backupDir, err := bm.Backup()
	if err != nil {
		t.Fatalf("Backup() error: %v", err)
	}

	if backupDir == oldBackup {
		t.Error("expected new backup, not the old one without manifest")
	}

	// Verify new backup has manifest with version
	manifest, err := ReadManifest(backupDir)
	if err != nil {
		t.Fatalf("ReadManifest() error: %v", err)
	}
	if manifest == nil {
		t.Fatal("manifest is nil")
	}
	if manifest.Version != "0.0.1" {
		t.Errorf("expected version '0.0.1', got '%s'", manifest.Version)
	}
}

func TestBackupManager_BackupWithOldVersion(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	graphDB := filepath.Join(indexPath, "graph.db")
	store, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&graph.Node{Name: "v1", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Logf("cleanup: close store: %v", err)
	}

	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	// Create a backup with old version (0.0.0)
	oldBackup := filepath.Join(backupPath, "20260101-000000")
	if err := os.MkdirAll(oldBackup, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldBackup, "graph.db"), []byte("old-data"), 0644); err != nil {
		t.Fatal(err)
	}
	oldManifest := &BackupManifest{
		Version:    "0.0.0",
		Components: make(map[string]ComponentInfo),
	}
	oldManifest.Components["graph.db"] = ComponentInfo{
		Size:     8,
		MTime:    time.Now(),
		BackedUp: true,
		IsDir:    false,
	}
	if err := WriteManifest(oldBackup, oldManifest); err != nil {
		t.Fatal(err)
	}

	// Modify the index
	os.Remove(graphDB)
	store2, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store2.UpsertNode(&graph.Node{Name: "v2", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store2.Close(); err != nil {
		t.Logf("cleanup: close store2: %v", err)
	}

	// Backup should create new backup (old version ignored)
	backupDir, err := bm.Backup()
	if err != nil {
		t.Fatalf("Backup() error: %v", err)
	}

	if backupDir == oldBackup {
		t.Error("expected new backup, not the old version 0 backup")
	}

	// Verify new backup has correct version
	manifest, err := ReadManifest(backupDir)
	if err != nil {
		t.Fatal(err)
	}
	if manifest == nil {
		t.Fatal("manifest is nil")
	}
	if manifest.Version != "0.0.1" {
		t.Errorf("expected version '0.0.1', got '%s'", manifest.Version)
	}
}

func TestBackupManager_BackupWithCurrentVersionNoChange(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")
	backupPath := filepath.Join(dir, "backups")

	if err := os.MkdirAll(indexPath, 0755); err != nil {
		t.Fatal(err)
	}
	graphDB := filepath.Join(indexPath, "graph.db")
	store, err := graph.CreateStore(graphDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&graph.Node{Name: "test", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Logf("cleanup: close store: %v", err)
	}

	bm := CreateBackupManager(indexPath, backupPath, 1, "0.0.1", 0)

	// First backup
	backupDir1, err := bm.Backup()
	if err != nil {
		t.Fatalf("first Backup() error: %v", err)
	}

	// Second backup (nothing changed)
	backupDir2, err := bm.Backup()
	if err != nil {
		t.Fatalf("second Backup() error: %v", err)
	}

	// Should return same backup (no new backup created)
	if backupDir1 != backupDir2 {
		t.Errorf("expected same backup when nothing changed, got %s and %s", backupDir1, backupDir2)
	}
}
