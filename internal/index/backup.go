package index

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var indexComponents = []string{"graph.db", "vector", "bm25"}

type BackupService interface {
	Backup() (string, error)
	Restore(dir string) error
	LatestBackup() (string, error)
	ListBackups() ([]string, error)
	BackupSize(dir string) (int64, error)
}

type BackupManager struct {
	indexPath     string
	backupPath    string
	maxBackups    int
	backupVersion string
	copier        *FileCopier
	validator     *SQLiteValidator
}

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

func (b *BackupManager) Backup() (string, error) {
	if _, err := os.Stat(b.indexPath); os.IsNotExist(err) {
		return "", nil
	}

	latest, _ := b.LatestBackup()
	if latest != "" {
		prevManifest, err := ReadManifest(latest)
		if err == nil && prevManifest != nil {
			if prevManifest.Version == b.backupVersion && !b.needsBackup(prevManifest) {
				return latest, nil
			}
		}
	}

	timestamp := time.Now().Format("20060102-150405")
	dest := filepath.Join(b.backupPath, timestamp)

	if err := os.MkdirAll(dest, 0700); err != nil {
		return "", fmt.Errorf("create backup dir: %w", err)
	}

	manifest := &BackupManifest{
		Version:    b.backupVersion,
		Timestamp:  time.Now(),
		Components: make(map[string]ComponentInfo),
	}

	for _, name := range indexComponents {
		src := filepath.Join(b.indexPath, name)
		dst := filepath.Join(dest, name)

		info, err := componentInfo(src)
		if err != nil {
			continue
		}

		changed := latest == ""
		if !changed {
			prevManifest, _ := ReadManifest(latest)
			if prevManifest != nil && prevManifest.Version == b.backupVersion {
				if prev, ok := prevManifest.Components[name]; ok {
					changed = !info.MTime.Equal(prev.MTime) || info.Size != prev.Size
				} else {
					changed = true
				}
			} else {
				changed = true
			}
		}

		if !changed {
			continue
		}

		if info.IsDir {
			if err := b.copier.CopyDir(src, dst); err != nil {
				return "", fmt.Errorf("backup %s: %w", name, err)
			}
		} else {
			if err := b.copier.CopyFile(src, dst); err != nil {
				return "", fmt.Errorf("backup %s: %w", name, err)
			}
		}

		info.BackedUp = true
		manifest.Components[name] = info
	}

	hasAny := false
	for _, c := range manifest.Components {
		if c.BackedUp {
			hasAny = true
			break
		}
	}
	if !hasAny {
		os.RemoveAll(dest)
		return latest, nil
	}

	if err := WriteManifest(dest, manifest); err != nil {
		return "", fmt.Errorf("write manifest: %w", err)
	}

	b.cleanup()
	return dest, nil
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

func (b *BackupManager) LatestBackup() (string, error) {
	entries, err := os.ReadDir(b.backupPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("no backups found")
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
		return "", fmt.Errorf("no backups found")
	}

	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	return filepath.Join(b.backupPath, dirs[0]), nil
}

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
