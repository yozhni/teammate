package index

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var indexComponents = []string{"graph.db", "vector", "bm25"}

// ErrNoBackups indicates there are no backups available yet.
var ErrNoBackups = errors.New("no backups found")

// BackupService defines the interface for managing index backups.
type BackupService interface {
	Backup() (string, error)
	Restore(dir string) error
	LatestBackup() (string, error)
	ListBackups() ([]string, error)
	BackupSize(dir string) (int64, error)
}

// BackupManager implements BackupService with incremental backup and rotation.
type BackupManager struct {
	indexPath     string
	backupPath    string
	maxBackups    int
	backupVersion string
	copier        *FileCopier
	validator     *SQLiteValidator
}

// CreateBackupManager creates a BackupManager with the given paths and retention settings.
func CreateBackupManager(indexPath, backupPath string, maxBackups int, backupVersion string) *BackupManager {
	if maxBackups <= 0 {
		maxBackups = 1
	}
	if backupVersion == "" {
		backupVersion = "0.0.1"
	}
	return &BackupManager{
		indexPath:     indexPath,
		backupPath:    backupPath,
		maxBackups:    maxBackups,
		backupVersion: backupVersion,
		copier:        &FileCopier{},
		validator:     &SQLiteValidator{},
	}
}

// Backup creates an incremental backup of the index, returning the backup directory.
func (b *BackupManager) Backup() (string, error) {
	if _, err := os.Stat(b.indexPath); os.IsNotExist(err) {
		return "", nil
	}

	latest, err := b.LatestBackup()
	if err != nil && !errors.Is(err, ErrNoBackups) {
		return "", fmt.Errorf("get latest backup: %w", err)
	}
	if b.canSkipBackup(latest) {
		return latest, nil
	}

	dest, err := b.createBackupDir()
	if err != nil {
		return "", err
	}

	manifest := &BackupManifest{
		Version:    b.backupVersion,
		Timestamp:  time.Now(),
		Components: make(map[string]ComponentInfo),
	}

	if err := b.backupComponents(manifest, latest, dest); err != nil {
		return "", err
	}

	if !hasAnyBackedUp(manifest) {
		os.RemoveAll(dest)
		return latest, nil
	}

	if err := WriteManifest(dest, manifest); err != nil {
		return "", fmt.Errorf("write manifest: %w", err)
	}

	b.cleanup()
	return dest, nil
}

// canSkipBackup returns true if the latest backup is still valid and unchanged.
func (b *BackupManager) canSkipBackup(latest string) bool {
	if latest == "" {
		return false
	}
	prevManifest, err := ReadManifest(latest)
	if err != nil || prevManifest == nil {
		return false
	}
	return prevManifest.Version == b.backupVersion && !b.needsBackup(prevManifest)
}

// createBackupDir creates a timestamped backup directory and returns its path.
func (b *BackupManager) createBackupDir() (string, error) {
	timestamp := time.Now().Format("20060102-150405")
	dest := filepath.Join(b.backupPath, timestamp)
	if err := os.MkdirAll(dest, 0700); err != nil {
		return "", fmt.Errorf("create backup dir: %w", err)
	}
	return dest, nil
}

// backupComponents iterates over index components and copies changed ones to dest.
// Returns an error only if a copy operation fails.
func (b *BackupManager) backupComponents(manifest *BackupManifest, latest, dest string) error {
	for _, name := range indexComponents {
		src := filepath.Join(b.indexPath, name)
		dst := filepath.Join(dest, name)

		info, err := componentInfo(src)
		if err != nil {
			continue
		}

		if !b.componentChanged(name, info, latest) {
			continue
		}

		if err := b.copyComponent(src, dst, info, name); err != nil {
			return err
		}

		info.BackedUp = true
		manifest.Components[name] = info
	}
	return nil
}

// componentChanged returns true if the component has changed since the last backup.
func (b *BackupManager) componentChanged(name string, info ComponentInfo, latest string) bool {
	if latest == "" {
		return true
	}
	prevManifest, err := ReadManifest(latest)
	if err != nil || prevManifest == nil {
		return true
	}
	if prevManifest.Version != b.backupVersion {
		return true
	}
	prev, ok := prevManifest.Components[name]
	if !ok {
		return true
	}
	return !info.MTime.Equal(prev.MTime) || info.Size != prev.Size
}

// copyComponent copies a single component (file or directory) from src to dst.
func (b *BackupManager) copyComponent(src, dst string, info ComponentInfo, name string) error {
	if info.IsDir {
		if err := b.copier.CopyDir(src, dst); err != nil {
			return fmt.Errorf("backup %s: %w", name, err)
		}
	} else {
		if err := b.copier.CopyFile(src, dst); err != nil {
			return fmt.Errorf("backup %s: %w", name, err)
		}
	}
	return nil
}

// hasAnyBackedUp returns true if the manifest contains at least one backed-up component.
func hasAnyBackedUp(manifest *BackupManifest) bool {
	for _, c := range manifest.Components {
		if c.BackedUp {
			return true
		}
	}
	return false
}

func (b *BackupManager) needsBackup(prev *BackupManifest) bool {
	for _, name := range indexComponents {
		src := filepath.Join(b.indexPath, name)
		info, err := componentInfo(src)
		if err != nil {
			continue
		}
		if prev, ok := prev.Components[name]; ok {
			if !info.MTime.Equal(prev.MTime) {
				return true
			}
			if !info.IsDir && info.Size != prev.Size {
				return true
			}
		} else {
			return true
		}
	}
	return false
}

// Restore replaces the current index with a validated backup from the given directory.
func (b *BackupManager) Restore(backupDir string) error {
	cleanBackup, err := filepath.Abs(backupDir)
	if err != nil {
		return fmt.Errorf("invalid backup path")
	}
	cleanBackup = filepath.Clean(cleanBackup)

	absBackupPath, err := filepath.Abs(b.backupPath)
	if err != nil {
		return fmt.Errorf("invalid backup root")
	}

	if !strings.HasPrefix(cleanBackup, filepath.Clean(absBackupPath)+string(filepath.Separator)) &&
		cleanBackup != filepath.Clean(absBackupPath) {
		return fmt.Errorf("backup path outside allowed directory")
	}

	if _, err := os.Stat(cleanBackup); os.IsNotExist(err) {
		return fmt.Errorf("backup does not exist")
	}

	tempDir := cleanBackup + ".restore-tmp"
	os.RemoveAll(tempDir)

	if err := b.copier.CopyDir(cleanBackup, tempDir); err != nil {
		os.RemoveAll(tempDir)
		return fmt.Errorf("copy to temp: %w", err)
	}

	if err := b.validator.ValidateGraphDB(tempDir); err != nil {
		os.RemoveAll(tempDir)
		return fmt.Errorf("validate restore: %w", err)
	}

	if err := os.RemoveAll(b.indexPath); err != nil {
		os.RemoveAll(tempDir)
		return fmt.Errorf("remove index: %w", err)
	}

	if err := os.Rename(tempDir, b.indexPath); err != nil {
		return fmt.Errorf("move restored index: %w", err)
	}

	return nil
}

// LatestBackup returns the path to the most recent backup directory.
func (b *BackupManager) LatestBackup() (string, error) {
	entries, err := os.ReadDir(b.backupPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", ErrNoBackups
		}
		return "", fmt.Errorf("read backups: %w", err)
	}

	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}

	if len(dirs) == 0 {
		return "", ErrNoBackups
	}

	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	return filepath.Join(b.backupPath, dirs[0]), nil
}

// ListBackups returns the names of all available backup directories sorted by date.
func (b *BackupManager) ListBackups() ([]string, error) {
	entries, err := os.ReadDir(b.backupPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read backups: %w", err)
	}

	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}

	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	return dirs, nil
}

// BackupSize returns the total size in bytes of all files in the given backup directory.
func (b *BackupManager) BackupSize(backupDir string) (int64, error) {
	var total int64
	err := filepath.Walk(backupDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total, err
}

func (b *BackupManager) cleanup() {
	entries, err := os.ReadDir(b.backupPath)
	if err != nil {
		return
	}

	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}

	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))

	for i := b.maxBackups; i < len(dirs); i++ {
		os.RemoveAll(filepath.Join(b.backupPath, dirs[i]))
	}
}
