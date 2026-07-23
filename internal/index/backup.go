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

	latest, _ := b.LatestBackup()
	if latest != "" {
		prevManifest, err := ReadManifest(latest)
		if err == nil && prevManifest != nil {
			if !b.needsBackup(prevManifest) {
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
		Timestamp:  time.Now(),
		Components: make(map[string]ComponentInfo),
	}

	components := []string{"graph.db", "vector", "bm25"}
	for _, name := range components {
		src := filepath.Join(b.indexPath, name)
		dst := filepath.Join(dest, name)

		info, err := componentInfo(src)
		if err != nil {
			continue
		}

		changed := latest == ""
		if !changed {
			prevManifest, _ := ReadManifest(latest)
			if prev, ok := prevManifest.Components[name]; ok {
				changed = !info.MTime.Equal(prev.MTime) || info.Size != prev.Size
			} else {
				changed = true
			}
		}

		if !changed {
			continue
		}

		if info.IsDir {
			if err := copyDir(src, dst); err != nil {
				return "", fmt.Errorf("backup %s: %w", name, err)
			}
		} else {
			if err := copyFile(src, dst); err != nil {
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
	components := []string{"graph.db", "vector", "bm25"}
	for _, name := range components {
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

	if err := copyDir(cleanBackup, tempDir); err != nil {
		os.RemoveAll(tempDir)
		return fmt.Errorf("copy to temp: %w", err)
	}

	if err := validateRestore(tempDir); err != nil {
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

func validateRestore(dir string) error {
	graphDB := filepath.Join(dir, "graph.db")
	if _, err := os.Stat(graphDB); err == nil {
		f, err := os.Open(graphDB)
		if err != nil {
			return fmt.Errorf("open graph.db: %w", err)
		}
		header := make([]byte, 16)
		n, _ := f.Read(header)
		f.Close()
		if n < 16 || string(header[:16]) != "SQLite format 3\x00" {
			return fmt.Errorf("graph.db: not a valid SQLite file")
		}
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

		return copyFile(path, dest)
	})
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	return os.WriteFile(dst, data, info.Mode())
}
