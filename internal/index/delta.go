package index

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// DeltaDetector checks which index components have changed.
type DeltaDetector struct {
	indexPath     string
	backupPath    string
	backupVersion string
}

// CreateDeltaDetector creates a DeltaDetector.
func CreateDeltaDetector(indexPath, backupPath, backupVersion string) *DeltaDetector {
	return &DeltaDetector{
		indexPath:     indexPath,
		backupPath:    backupPath,
		backupVersion: backupVersion,
	}
}

// CanSkipBackup returns true if the latest backup is still valid and unchanged.
func (dd *DeltaDetector) CanSkipBackup() bool {
	latest, err := dd.latestBackup()
	if err != nil || latest == "" {
		return false
	}
	prevManifest, err := ReadManifest(latest)
	if err != nil || prevManifest == nil {
		return false
	}
	if prevManifest.Version != dd.backupVersion {
		return false
	}
	return !dd.needsBackup(prevManifest)
}

// ComponentChanged returns true if the component has changed since the last backup.
func (dd *DeltaDetector) ComponentChanged(name string, info ComponentInfo, latest string) bool {
	if latest == "" {
		return true
	}
	prevManifest, err := ReadManifest(latest)
	if err != nil || prevManifest == nil {
		return true
	}
	if prevManifest.Version != dd.backupVersion {
		return true
	}
	return componentDelta(name, info, prevManifest)
}

// needsBackup checks if any component has changed.
func (dd *DeltaDetector) needsBackup(prev *BackupManifest) bool {
	for _, name := range indexComponents {
		src := filepath.Join(dd.indexPath, name)
		info, err := componentInfo(src)
		if err != nil {
			continue
		}
		if componentDelta(name, info, prev) {
			return true
		}
	}
	return false
}

// componentDelta checks if a single component has changed compared to the manifest.
func componentDelta(name string, info ComponentInfo, prev *BackupManifest) bool {
	prevInfo, ok := prev.Components[name]
	if !ok {
		return true
	}
	return !info.MTime.Equal(prevInfo.MTime) || info.Size != prevInfo.Size
}

// latestBackup returns the path to the most recent backup directory.
func (dd *DeltaDetector) latestBackup() (string, error) {
	entries, err := os.ReadDir(dd.backupPath)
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

	// Sort in reverse order (newest first)
	for i := 0; i < len(dirs)-1; i++ {
		for j := i + 1; j < len(dirs); j++ {
			if dirs[i] < dirs[j] {
				dirs[i], dirs[j] = dirs[j], dirs[i]
			}
		}
	}
	return filepath.Join(dd.backupPath, dirs[0]), nil
}

// LatestBackup returns the path to the most recent backup directory.
func (dd *DeltaDetector) LatestBackup() (string, error) {
	return dd.latestBackup()
}

// ListBackups returns the names of all available backup directories sorted by date.
func (dd *DeltaDetector) ListBackups() ([]string, error) {
	entries, err := os.ReadDir(dd.backupPath)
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

	// Sort in reverse order (newest first)
	for i := 0; i < len(dirs)-1; i++ {
		for j := i + 1; j < len(dirs); j++ {
			if dirs[i] < dirs[j] {
				dirs[i], dirs[j] = dirs[j], dirs[i]
			}
		}
	}
	return dirs, nil
}

// ErrNoBackups indicates there are no backups available yet.
var ErrNoBackups = errors.New("no backups found")
