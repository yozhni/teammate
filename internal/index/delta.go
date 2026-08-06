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

// NewDeltaDetector creates a DeltaDetector.
func NewDeltaDetector(indexPath, backupPath, backupVersion string) *DeltaDetector {
	return &DeltaDetector{
		indexPath:     indexPath,
		backupPath:    backupPath,
		backupVersion: backupVersion,
	}
}

// CanSkipBackup returns true if the latest backup is still valid and unchanged.
func (dd *DeltaDetector) CanSkipBackup(latest string) bool {
	if latest == "" {
		return false
	}
	prevManifest, err := ReadManifest(latest)
	if err != nil || prevManifest == nil {
		return false
	}
	return prevManifest.Version == dd.backupVersion && !dd.hasComponentChanges(prevManifest)
}

// NeedsBackup returns true if any component has changed since the last backup.
func (dd *DeltaDetector) NeedsBackup() (bool, error) {
	latest, err := dd.LatestBackup()
	if err != nil && !errors.Is(err, ErrNoBackups) {
		return false, fmt.Errorf("get latest backup: %w", err)
	}
	if latest == "" {
		return true, nil
	}

	prevManifest, err := ReadManifest(latest)
	if err != nil || prevManifest == nil {
		return true, nil
	}

	return dd.hasComponentChanges(prevManifest), nil
}

// hasComponentChanges checks if any component has changed since the last backup.
func (dd *DeltaDetector) hasComponentChanges(prev *BackupManifest) bool {
	for _, name := range indexComponents {
		if dd.componentHasChanged(name, prev) {
			return true
		}
	}
	return false
}

// componentHasChanged checks if a specific component has changed.
func (dd *DeltaDetector) componentHasChanged(name string, prev *BackupManifest) bool {
	src := filepath.Join(dd.indexPath, name)
	info, err := componentInfo(src)
	if err != nil {
		return false
	}
	prevInfo, ok := prev.Components[name]
	if !ok {
		return true
	}
	return !info.MTime.Equal(prevInfo.MTime) || (!info.IsDir && info.Size != prevInfo.Size)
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
	prev, ok := prevManifest.Components[name]
	if !ok {
		return true
	}
	return !info.MTime.Equal(prev.MTime) || info.Size != prev.Size
}

// LatestBackup returns the path to the most recent backup directory.
func (dd *DeltaDetector) LatestBackup() (string, error) {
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
	sortStringsReverse(dirs)
	return filepath.Join(dd.backupPath, dirs[0]), nil
}

// sortStringsReverse sorts strings in reverse order.
func sortStringsReverse(s []string) {
	for i := 0; i < len(s)-1; i++ {
		for j := i + 1; j < len(s); j++ {
			if s[i] < s[j] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}
