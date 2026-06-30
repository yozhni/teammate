package index

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type BackupManager struct {
	indexPath  string
	backupPath string
	maxBackups int
}

func NewBackupManager(indexPath, backupPath string, maxBackups int) *BackupManager {
	return &BackupManager{
		indexPath:  indexPath,
		backupPath: backupPath,
		maxBackups: maxBackups,
	}
}

func (b *BackupManager) Backup() (string, error) {
	if _, err := os.Stat(b.indexPath); os.IsNotExist(err) {
		return "", nil
	}

	timestamp := time.Now().Format("20060102-150405")
	dest := filepath.Join(b.backupPath, timestamp)

	if err := copyDir(b.indexPath, dest); err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}

	b.cleanup()
	return dest, nil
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

	if err := os.RemoveAll(b.indexPath); err != nil {
		return fmt.Errorf("remove index: %w", err)
	}

	if err := copyDir(cleanBackup, b.indexPath); err != nil {
		return fmt.Errorf("restore: %w", err)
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

func copyDir(src, dst string) error {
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

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		return os.WriteFile(dest, data, info.Mode())
	})
}
