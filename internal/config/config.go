// Package config provides configuration loading for TeamMate.
//
// Configuration is loaded from config.yaml (YAML format).
// The embedded default config.yaml provides sensible defaults.
// Users can override any value by editing their local config.yaml.
//
// Config loading priority:
//  1. Embedded defaults (config.yaml compiled into binary)
//  2. User config file (overlays on top of defaults)
package config

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

//go:embed config.yaml
var defaultConfig []byte

const (
	// DefaultIndexPath is the default directory for storing index files.
	DefaultIndexPath = ".teammate/index"

	// DefaultBackupPath is the default directory for storing backups.
	DefaultBackupPath = ".teammate/backups"

	// DefaultMaxBackups is the default number of backups to keep.
	DefaultMaxBackups = 1

	// DefaultRRFK is the default k parameter for Reciprocal Rank Fusion.
	DefaultRRFK = 60
)

// ResolveDefaults fills in empty config fields with their default values.
func ResolveDefaults(cfg *Config) {
	if cfg.Indexing.IndexPath == "" {
		cfg.Indexing.IndexPath = DefaultIndexPath
	}
	if cfg.Indexing.BackupPath == "" {
		cfg.Indexing.BackupPath = DefaultBackupPath
	}
	if cfg.Indexing.MaxBackups <= 0 {
		cfg.Indexing.MaxBackups = DefaultMaxBackups
	}
	if cfg.Indexing.RRFK <= 0 {
		cfg.Indexing.RRFK = DefaultRRFK
	}
}

// Config is the top-level configuration.
type Config struct {
	LLM      LLMConfig     `yaml:"llm"`
	Indexing IndexingConfig `yaml:"indexing"`
}

// LLMConfig holds Ollama connection settings.
type LLMConfig struct {
	// Model is the Ollama embedding model name.
	// Downloaded automatically on first use.
	Model string `yaml:"model"`

	// OllamaURL is the base URL for the Ollama API.
	// Default: "http://localhost:11434"
	// Why 11434? It's Ollama's default listen port.
	// Change if Ollama runs elsewhere:
	//   OLLAMA_HOST=0.0.0.0:9999 ollama serve
	//   Then set: ollama_url: "http://localhost:9999"
	OllamaURL string `yaml:"ollama_url"`

	// EmbedTimeout is the timeout for embedding requests (e.g., "30s", "2m", "5m").
	// Why 5m? Model cold start can take 30-60s on first run.
	// Large projects (50+ chunks) may take minutes to embed.
	// Default: "5m"
	EmbedTimeout string `yaml:"embed_timeout"`

	// EmbedBatchSize is the number of chunks to embed per request.
	// Smaller = safer against timeouts, larger = fewer requests.
	// Default: 32
	EmbedBatchSize int `yaml:"embed_batch_size"`
}

// IndexingConfig controls file indexing behavior.
type IndexingConfig struct {
	// ExcludeDirs lists directory names to skip during indexing.
	ExcludeDirs []string `yaml:"exclude"`

	// IndexPath is where to store the index files.
	// Default: ".teammate/index"
	IndexPath string `yaml:"index_path"`

	// BackupPath is where to store backup files before re-indexing.
	// Default: ".teammate/backups"
	BackupPath string `yaml:"backup_path"`

	// MaxBackups is the maximum number of backups to keep.
	// Older backups are deleted when this limit is exceeded.
	// Default: 1
	MaxBackups int `yaml:"max_backups"`

	// RRFK is the k parameter for Reciprocal Rank Fusion.
	// Higher values give more weight to lower-ranked results.
	// Default: 60
	RRFK int `yaml:"rrf_k"`
}

// DefaultConfig returns the embedded default configuration.
func DefaultConfig() *Config {
	cfg := &Config{}
	if err := yaml.Unmarshal(defaultConfig, cfg); err != nil {
		panic("invalid embedded config: " + err.Error())
	}
	return cfg
}

// Load reads config from the given path, merged on top of defaults.
// If path is empty or file doesn't exist, returns pure defaults.
// Returns error only on invalid YAML or read permission issues.
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}

	return cfg, nil
}

// FindConfigFile searches for config.yaml in the given root directory,
// then falls back to $HOME/.teammate/config.yaml.
// Returns empty string if no config file found (defaults will be used).
func FindConfigFile(root string) string {
	// Check project root
	localPath := filepath.Join(root, "config.yaml")
	if _, err := os.Stat(localPath); err == nil {
		return localPath
	}

	// Check home directory
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	homePath := filepath.Join(home, ".teammate", "config.yaml")
	if _, err := os.Stat(homePath); err == nil {
		return homePath
	}

	return ""
}
