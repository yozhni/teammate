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
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

//go:embed config.yaml
var defaultConfig []byte

// maxConfigFileSize is the largest config file Load will read, in bytes.
const maxConfigFileSize = 1 << 20 // 1 MB

// Config is the top-level configuration.
type Config struct {
	LLM      LLMConfig      `yaml:"llm"`
	Indexing IndexingConfig `yaml:"indexing"`
	Ranking  RankingConfig  `yaml:"ranking"`
	Parser   ParserConfig   `yaml:"parser"`
	MCP      MCPConfig      `yaml:"mcp"`
	Latency  LatencyConfig  `yaml:"latency"`
	Agent    AgentConfig    `yaml:"agent"`
}

// Edit permission values for AgentConfig.Edits.
const (
	// EditsAsk requires an explicit flag or one-time confirmation before writing.
	EditsAsk = "ask"
	// EditsAllow permits writes without a prompt.
	EditsAllow = "allow"
	// EditsDeny is an administrator kill-switch; flags cannot override it.
	EditsDeny = "deny"
)

// Plan mode values for AgentConfig.Plan.
const (
	// PlanManual waits for approval of the tests and plan before code.
	PlanManual = "manual"
	// PlanAuto records the tests and plan and proceeds.
	PlanAuto = "auto"
)

// Sandbox mode values for AgentConfig.Sandbox.
const (
	// SandboxNone runs tests in the user's environment.
	SandboxNone = "none"
	// SandboxDocker runs tests in a restricted Docker container.
	SandboxDocker = "docker"
)

// Git commit and push policy values for GitConfig.
const (
	// GitOnGreen commits after the configured test suite passes.
	GitOnGreen = "on_green"
	// GitManual waits for an explicit request before committing or pushing.
	GitManual = "manual"
	// GitOff disables the operation.
	GitOff = "off"
	// GitAuto pushes the feature branch without a prompt.
	GitAuto = "auto"
)

// AgentConfig controls the feature-delivery agent. The zero value is safe:
// writes ask for permission, verification is disabled, the plan needs approval
// and git operations are manual.
type AgentConfig struct {
	// Edits is the write permission: "ask", "allow" or "deny".
	// Default: "ask"
	Edits string `yaml:"edits"`

	// TestCommand is the single allowlisted command used to verify an edit,
	// for example "go test ./...". Empty disables verification and marks an
	// edit as unverified.
	TestCommand string `yaml:"test_command"`

	// TestTimeout bounds one test run (Go duration string, e.g. "5m").
	// Default: "5m"
	TestTimeout string `yaml:"test_timeout"`

	// ModelTimeout bounds one planning or coding model call (Go duration
	// string, e.g. "3m"). Feature prompts return a whole file and routinely
	// exceed the shorter Q&A chat timeout.
	// Default: "3m"
	ModelTimeout string `yaml:"model_timeout"`

	// Sandbox selects where TestCommand runs: "none" or "docker".
	// Default: "none"
	Sandbox string `yaml:"sandbox"`

	// SandboxImage is the container image used when Sandbox is "docker".
	// It is required in that mode.
	SandboxImage string `yaml:"sandbox_image"`

	// SandboxModuleCache is the host Go module cache mounted read-only at
	// /gomodcache when Sandbox is "docker". The container has no network, so a
	// repository with dependencies needs this cache to build. Empty means the
	// tests must be dependency-free.
	SandboxModuleCache string `yaml:"sandbox_module_cache"`

	// Plan is the approval checkpoint: "manual" or "auto".
	// Default: "manual"
	Plan string `yaml:"plan"`

	// Git controls commit and push behaviour.
	Git GitConfig `yaml:"git"`

	// MaxFiles bounds how many files one run may edit.
	// Default: 20
	MaxFiles int `yaml:"max_files"`

	// MaxSteps bounds the agent's tool calls in one run.
	// Default: 40
	MaxSteps int `yaml:"max_steps"`

	// BudgetMinutes bounds one run's wall-clock time.
	// Default: 30
	BudgetMinutes int `yaml:"budget_minutes"`
}

// GitConfig controls the feature branch delivery step.
type GitConfig struct {
	// Commit is "on_green", "manual" or "off".
	// Default: "manual"
	Commit string `yaml:"commit"`

	// Push is "auto", "manual" or "off".
	// Default: "manual"
	Push string `yaml:"push"`

	// Remote is the push target.
	// Default: "origin"
	Remote string `yaml:"remote"`
}

// EffectiveEdits returns the normalised edit permission.
func (a AgentConfig) EffectiveEdits() string {
	if a.Edits == "" {
		return EditsAsk
	}
	return a.Edits
}

// EffectivePlan returns the normalised plan mode.
func (a AgentConfig) EffectivePlan() string {
	if a.Plan == "" {
		return PlanManual
	}
	return a.Plan
}

// EffectiveSandbox returns the normalised sandbox mode.
func (a AgentConfig) EffectiveSandbox() string {
	if a.Sandbox == "" {
		return SandboxNone
	}
	return a.Sandbox
}

// TestTimeoutDuration parses TestTimeout and returns the default when unset.
func (a AgentConfig) TestTimeoutDuration() (time.Duration, error) {
	value := a.TestTimeout
	if value == "" {
		value = "5m"
	}
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("agent.test_timeout: %w", err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("agent.test_timeout must be positive")
	}
	return d, nil
}

// ModelTimeoutDuration parses ModelTimeout and returns the default when unset.
func (a AgentConfig) ModelTimeoutDuration() (time.Duration, error) {
	value := a.ModelTimeout
	if value == "" {
		value = "3m"
	}
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("agent.model_timeout: %w", err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("agent.model_timeout must be positive")
	}
	return d, nil
}

// Validate checks the agent settings and fills defaults for unset values.
func (a *AgentConfig) Validate() error {
	a.applyDefaults()
	if err := a.validateEnums(); err != nil {
		return err
	}
	if err := a.validateTimeouts(); err != nil {
		return err
	}
	return a.validateBudgets()
}

// applyDefaults fills unset agent settings with their documented defaults.
func (a *AgentConfig) applyDefaults() {
	a.Edits = a.EffectiveEdits()
	a.Plan = a.EffectivePlan()
	a.Sandbox = a.EffectiveSandbox()
	if a.Git.Commit == "" {
		a.Git.Commit = GitManual
	}
	if a.Git.Push == "" {
		a.Git.Push = GitManual
	}
	if a.Git.Remote == "" {
		a.Git.Remote = "origin"
	}
}

// validateEnums rejects values outside each documented choice.
func (a *AgentConfig) validateEnums() error {
	choices := []struct {
		name  string
		value string
		valid []string
	}{
		{"agent.edits", a.Edits, []string{EditsAsk, EditsAllow, EditsDeny}},
		{"agent.plan", a.Plan, []string{PlanManual, PlanAuto}},
		{"agent.sandbox", a.Sandbox, []string{SandboxNone, SandboxDocker}},
		{"agent.git.commit", a.Git.Commit, []string{GitOnGreen, GitManual, GitOff}},
		{"agent.git.push", a.Git.Push, []string{GitAuto, GitManual, GitOff}},
	}
	for _, choice := range choices {
		if !slices.Contains(choice.valid, choice.value) {
			return fmt.Errorf("%s must be one of %s, got %q",
				choice.name, strings.Join(choice.valid, ", "), choice.value)
		}
	}
	if a.Sandbox == SandboxDocker && strings.TrimSpace(a.SandboxImage) == "" {
		return fmt.Errorf("agent.sandbox_image is required when agent.sandbox is docker")
	}
	if cache := strings.TrimSpace(a.SandboxModuleCache); cache != "" && !filepath.IsAbs(cache) {
		return fmt.Errorf("agent.sandbox_module_cache must be an absolute path, got %q", cache)
	}
	return nil
}

// validateTimeouts rejects unparseable or non-positive timeouts.
func (a *AgentConfig) validateTimeouts() error {
	if _, err := a.TestTimeoutDuration(); err != nil {
		return err
	}
	if _, err := a.ModelTimeoutDuration(); err != nil {
		return err
	}
	return nil
}

// validateBudgets rejects negative budgets.
func (a *AgentConfig) validateBudgets() error {
	if a.MaxFiles < 0 || a.MaxSteps < 0 || a.BudgetMinutes < 0 {
		return fmt.Errorf("agent budgets must not be negative")
	}
	return nil
}

// EffectiveAgentModel returns the model used for multi-step agent work: the
// explicit agent model, otherwise the chat model.
func (c *LLMConfig) EffectiveAgentModel() string {
	if c.AgentModel != "" {
		return c.AgentModel
	}
	return c.ChatModel
}

// LatencyConfig holds budgets for the live latency test
// (tests/integration/latency_test.go). Not used by production code paths.
type LatencyConfig struct {
	// WarmLoad is the maximum model load time for a warm (resident) query.
	// Format: Go duration string (e.g. "2s").
	// Default: "2s"
	WarmLoad string `yaml:"warm_load"`

	// Eval is the maximum generation (inference) time for a short warm query.
	// Format: Go duration string (e.g. "10s").
	// Default: "10s"
	Eval string `yaml:"eval"`

	// Search is the maximum time for a single search query (embed + hybrid search).
	// Format: Go duration string (e.g. "2s").
	// Default: "2s"
	Search string `yaml:"search"`
}

// MCPConfig controls MCP server behavior.
type MCPConfig struct {
	// Host is the listen host for HTTP transport.
	// Default: "127.0.0.1"
	Host string `yaml:"host"`

	// Port is the listen port for HTTP transport.
	// Default: 8787
	Port int `yaml:"port"`

	// Transport is the default transport type: "stdio" or "http".
	// Default: "stdio"
	Transport string `yaml:"transport"`
}

// Addr returns host:port string.
func (m MCPConfig) Addr() string {
	return fmt.Sprintf("%s:%d", m.Host, m.Port)
}

// ParserConfig controls parser behavior and file limits.
type ParserConfig struct {
	// MaxFileSize is the maximum file size in bytes the parser will process.
	// Files larger than this are skipped with an error.
	// Default: 52428800 (50MB)
	MaxFileSize int `yaml:"max_file_size"`

	// MaxCacheEntries is the maximum number of parsed ASTs held in the LRU cache.
	// Older entries are evicted when this limit is exceeded.
	// Default: 1000
	MaxCacheEntries int `yaml:"max_cache_entries"`
}

// RankingConfig controls search result ranking.
type RankingConfig struct {
	// CodeWeight boosts code chunks over doc chunks in hybrid search.
	// 1.0 = equal, 1.25 = 25% boost for code, 1.5 = 50% boost.
	// Default: 1.25
	CodeWeight float64 `yaml:"code_weight"`

	// MinSimilarity is the minimum cosine similarity threshold for vector search results.
	// Results below this score are filtered out before RRF merge.
	// Set lower for large projects, higher for small projects.
	// Default: 0.22
	MinSimilarity float64 `yaml:"min_similarity"`
}

// EmbedConfig overrides the embedding backend for hybrid setups.
// An empty Provider leaves embeddings on local Ollama (the default), even when
// chat uses a hosted provider.
type EmbedConfig struct {
	// Provider overrides the embedding provider ("ollama" default, or a hosted
	// OpenAI-compatible provider). Switching embedding provider requires re-indexing.
	Provider string `yaml:"provider"`

	// BaseURL overrides the embedding endpoint.
	BaseURL string `yaml:"base_url"`

	// APIKey overrides the embedding provider key.
	APIKey string `yaml:"api_key"`

	// Model overrides the embedding model name.
	Model string `yaml:"model"`
}

// FallbackConfig configures an optional backup chat model.
// When Model is empty the fallback is disabled.
type FallbackConfig struct {
	// Provider overrides the fallback provider; defaults to llm.provider.
	Provider string `yaml:"provider"`

	// Model is the fallback chat model. Required to enable the fallback.
	Model string `yaml:"model"`

	// BaseURL overrides the fallback endpoint.
	BaseURL string `yaml:"base_url"`

	// APIKey overrides the fallback provider key.
	APIKey string `yaml:"api_key"`
}

// LLMConfig holds Ollama connection settings.
type LLMConfig struct {
	// Provider selects the LLM backend for chat and (unless overridden by Embed):
	// "ollama" (default, local), or a hosted OpenAI-compatible provider:
	// "google", "opencode", "openai", or "openai_compat".
	Provider string `yaml:"provider"`

	// BaseURL overrides the provider's endpoint.
	// For "ollama" it defaults to OllamaURL; for hosted providers it defaults to
	// the provider preset. Required for "openai_compat".
	BaseURL string `yaml:"base_url"`

	// APIKey authenticates hosted providers. Prefer environment variables:
	// TEAMMATE_API_KEY, then the provider standard (GEMINI_API_KEY/GOOGLE_API_KEY,
	// OPENCODE_API_KEY, OPENAI_API_KEY). Never logged or committed.
	APIKey string `yaml:"api_key"`

	// Embed overrides the embedding provider, enabling hybrid setups where chat
	// is hosted but embeddings stay on local Ollama (the default when unset).
	Embed EmbedConfig `yaml:"embed"`

	// Fallback is an optional backup chat model used when the primary fails.
	// Leave Model empty to disable fallback (errors are reported directly).
	Fallback FallbackConfig `yaml:"fallback"`

	// Model is the Ollama embedding model name.
	// Downloaded automatically on first use.
	Model string `yaml:"model"`

	// ChatModel is the Ollama chat model name.
	// Default: "qwen2.5-coder:7b"
	ChatModel string `yaml:"chat_model"`

	// AgentModel is the chat model used by the multi-step agent (query --agent).
	// Empty uses ChatModel. Default: "qwen2.5:3b" (faster on 8GB machines).
	AgentModel string `yaml:"agent_model"`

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

	// ChatTimeout is the timeout for chat requests (e.g., "30s", "1m", "2m").
	// Default: "30s"
	ChatTimeout string `yaml:"chat_timeout"`

	// KeepAlive keeps the chat model resident in memory after a request.
	// Format: Go duration string (e.g. "30m"). Empty = Ollama server default.
	// Fixes cold-start latency: the first query pays the load cost, follow-ups
	// within the window reuse the loaded model.
	KeepAlive string `yaml:"keep_alive"`

	// NumCtx is the context window (num_ctx) sent with every chat/generate
	// request. 0 derives the window from the machine at startup (RAM ceiling
	// and prefill-throughput ceiling via internal/memory). An explicit value
	// overrides the derivation and is clamped to what the RAM can fit.
	// Default: 0 (compute)
	NumCtx int `yaml:"num_ctx"`

	// MemoryMB is the total physical RAM in MB used to derive the context
	// budget and num_ctx. 0 = auto-detect from the OS. Override when other
	// applications compete for memory.
	// Default: 0 (auto-detect)
	MemoryMB int `yaml:"memory_mb"`

	// PrefillTokensPerSec is the warm prompt-processing throughput (tok/s)
	// used to bound prefill latency: a larger context is pointless if prefill
	// takes minutes. Measured 208-224 on the reference 8GB M1.
	// Default: 220
	PrefillTokensPerSec int `yaml:"prefill_tok_per_sec"`

	// MaxPrefillSeconds bounds prefill time per request in seconds.
	// Default: 40
	MaxPrefillSeconds int `yaml:"max_prefill_secs"`

	// MaxOutputTokens caps the tokens a chat/generate request may produce
	// (sent as num_predict). Bound generation time on slow machines; 0 = no cap.
	// Default: 600
	MaxOutputTokens int `yaml:"max_output_tokens"`

	// EmbedBatchSize is the number of chunks to embed per request.
	// Smaller = safer against timeouts, larger = fewer requests.
	// Default: 32
	EmbedBatchSize int `yaml:"embed_batch_size"`

	// PromptDir is the directory containing prompt templates.
	// Default: "configs/prompts"
	PromptDir string `yaml:"prompt_dir"`

	// MaxHistoryTurns is the number of prior conversation turns kept per query
	// session. 0 disables trimming (keep all turns).
	// Default: 20
	MaxHistoryTurns int `yaml:"max_history_turns"`
}

// IndexingConfig controls file indexing behavior.
type IndexingConfig struct {
	// ExcludeDirs lists directory names to skip during indexing.
	ExcludeDirs []string `yaml:"exclude"`

	// ExcludeExtensions lists file extensions to skip during indexing (e.g., ".md", ".yaml").
	ExcludeExtensions []string `yaml:"exclude_extensions"`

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

	// BackupVersion is the backup format version.
	// Increment when backup format changes to force new backups.
	// Old backups with earlier versions are superseded.
	// Default: "0.0.1"
	BackupVersion string `yaml:"backup_version"`

	// CollectDocs enables collecting documentation alongside code.
	// When true, indexes Markdown, diagrams, API specs, configs, schemas, dependencies.
	// Recommended: run `make check` before enabling to review staleness.
	// Default: true
	CollectDocs bool `yaml:"collect_docs"`

	// TestPatterns defines how test files are identified.
	TestPatterns TestPatterns `yaml:"test_patterns"`

	// TestPrefixExcludeExtensions lists extensions where test_ prefix is ignored.
	// Prevents false positives like test_config.yaml or test_schema.json.
	TestPrefixExcludeExtensions []string `yaml:"test_prefix_exclude_extensions"`
}

// TestPatterns defines filename patterns for identifying test files.
type TestPatterns struct {
	// Suffixes are filename suffixes that mark test files (e.g., "_test", "Test", "Tests").
	Suffixes []string `yaml:"suffixes"`

	// Prefixes are filename prefixes that mark test files (e.g., "test_").
	// Only matched against code file extensions.
	Prefixes []string `yaml:"prefixes"`

	// Substrings are filename substrings that mark test files (e.g., ".test.", ".spec.").
	Substrings []string `yaml:"substrings"`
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
//
//nolint:gocognit // file discovery, read, parse and validate are separate guards.
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path == "" {
		if err := cfg.Agent.Validate(); err != nil {
			return nil, err
		}
		return cfg, nil
	}

	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			if err := cfg.Agent.Validate(); err != nil {
				return nil, err
			}
			return cfg, nil
		}
		return nil, fmt.Errorf("read config %s: %w", filepath.Base(path), err)
	}
	if info.Size() > maxConfigFileSize {
		return nil, fmt.Errorf("config %s too large: %d bytes (max %d)", filepath.Base(path), info.Size(), maxConfigFileSize)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if err := cfg.Agent.Validate(); err != nil {
				return nil, err
			}
			return cfg, nil
		}
		return nil, fmt.Errorf("read config %s: %w", filepath.Base(path), err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", filepath.Base(path), err)
	}
	if err := cfg.Agent.Validate(); err != nil {
		return nil, fmt.Errorf("config %s: %w", filepath.Base(path), err)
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

// IsTestFile checks if a file path matches the test patterns defined in config.
// Returns true if the file is a test file based on suffix, prefix, or substring patterns.
func IsTestFile(path string, cfg *Config) bool {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext) // strip extension for suffix/prefix checks
	tp := cfg.Indexing.TestPatterns

	for _, s := range tp.Suffixes {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	for _, p := range tp.Prefixes {
		if strings.HasPrefix(name, p) && !isExcludedExt(ext, cfg) {
			return true
		}
	}
	for _, sub := range tp.Substrings {
		if strings.Contains(base, sub) {
			return true
		}
	}
	return false
}

// isExcludedExt checks if the extension is in the exclusion list for test_ prefix matching.
func isExcludedExt(ext string, cfg *Config) bool {
	return slices.Contains(cfg.Indexing.TestPrefixExcludeExtensions, ext)
}
