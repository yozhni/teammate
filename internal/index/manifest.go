package index

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// BackupManifest describes the contents and metadata of a single backup.
type BackupManifest struct {
	Version    string                   `json:"version"`
	Timestamp  time.Time                `json:"timestamp"`
	Components map[string]ComponentInfo `json:"components"`
}

// ComponentInfo stores metadata about a single component within a backup.
type ComponentInfo struct {
	Size     int64     `json:"size_bytes"`
	MTime    time.Time `json:"mtime"`
	BackedUp bool      `json:"backed_up"`
	IsDir    bool      `json:"is_dir"`
}

// WriteManifest serializes and writes the backup manifest to disk.
func WriteManifest(backupDir string, manifest *BackupManifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	path := filepath.Join(backupDir, "manifest.json")
	return os.WriteFile(path, data, 0644)
}

// maxManifestFileSize is the largest backup manifest ReadManifest will read, in bytes.
const maxManifestFileSize = 50 * 1024 * 1024 // 50 MB

// ReadManifest reads and parses the backup manifest from the given directory.
func ReadManifest(backupDir string) (*BackupManifest, error) {
	path := filepath.Join(backupDir, "manifest.json")
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	if info.Size() > maxManifestFileSize {
		return nil, fmt.Errorf("manifest too large: %d bytes (max %d)", info.Size(), maxManifestFileSize)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	var m BackupManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	return &m, nil
}

func componentInfo(path string) (ComponentInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return ComponentInfo{}, err
	}
	return ComponentInfo{
		Size:  info.Size(),
		MTime: info.ModTime(),
		IsDir: info.IsDir(),
	}, nil
}
