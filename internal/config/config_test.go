package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDefaultConfig_KeepAlive verifies the embedded default keeps the model
// resident for 30m so warm-start behavior is enabled out of the box.
func TestDefaultConfig_KeepAlive(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.LLM.KeepAlive != "30m" {
		t.Errorf("expected keep_alive 30m, got %q", cfg.LLM.KeepAlive)
	}
}

// TestDefaultConfig_NumCtx verifies the embedded default context window is
// 0 (computed at startup from RAM and prefill throughput) with documented
// memory/throughput defaults for the derivation.
func TestDefaultConfig_NumCtx(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.LLM.NumCtx != 0 {
		t.Errorf("expected num_ctx 0 (compute), got %d", cfg.LLM.NumCtx)
	}
	if cfg.LLM.MemoryMB != 0 {
		t.Errorf("expected memory_mb 0 (auto-detect), got %d", cfg.LLM.MemoryMB)
	}
	if cfg.LLM.PrefillTokensPerSec != 220 {
		t.Errorf("expected prefill_tok_per_sec 220, got %d", cfg.LLM.PrefillTokensPerSec)
	}
	if cfg.LLM.MaxPrefillSeconds != 40 {
		t.Errorf("expected max_prefill_secs 40, got %d", cfg.LLM.MaxPrefillSeconds)
	}
}

// TestLoad_KeepAliveOverride verifies a user config file can override the
// embedded keep_alive value and that the LLM section merges on top of defaults.
func TestLoad_KeepAliveOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "llm:\n  keep_alive: \"5m\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LLM.KeepAlive != "5m" {
		t.Errorf("expected keep_alive 5m, got %q", cfg.LLM.KeepAlive)
	}
	if cfg.LLM.NumCtx != 0 {
		t.Errorf("expected num_ctx to fall back to 0, got %d", cfg.LLM.NumCtx)
	}
}

// TestLoad_NumCtxOverride verifies a user config file can override num_ctx.
func TestLoad_NumCtxOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "llm:\n  num_ctx: 4096\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LLM.NumCtx != 4096 {
		t.Errorf("expected num_ctx 4096, got %d", cfg.LLM.NumCtx)
	}
}

// TestDefaultConfig_Provider verifies the embedded default provider is local Ollama.
func TestDefaultConfig_Provider(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.LLM.Provider != "ollama" {
		t.Errorf("expected provider ollama, got %q", cfg.LLM.Provider)
	}
}

// TestLoad_ProviderAndEmbed verifies hosted-provider and hybrid-embedding
// settings merge from a user config file.
func TestLoad_ProviderAndEmbed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "llm:\n" +
		"  provider: \"google\"\n" +
		"  base_url: \"https://example.test/v1\"\n" +
		"  api_key: \"secret\"\n" +
		"  embed:\n" +
		"    provider: \"ollama\"\n" +
		"    model: \"code-embed\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LLM.Provider != "google" {
		t.Errorf("provider = %q, want google", cfg.LLM.Provider)
	}
	if cfg.LLM.BaseURL != "https://example.test/v1" {
		t.Errorf("base_url = %q, want https://example.test/v1", cfg.LLM.BaseURL)
	}
	if cfg.LLM.APIKey != "secret" {
		t.Errorf("api_key = %q, want secret", cfg.LLM.APIKey)
	}
	if cfg.LLM.Embed.Provider != "ollama" {
		t.Errorf("embed.provider = %q, want ollama", cfg.LLM.Embed.Provider)
	}
	if cfg.LLM.Embed.Model != "code-embed" {
		t.Errorf("embed.model = %q, want code-embed", cfg.LLM.Embed.Model)
	}
	// Unset embed fields fall back to defaults (empty).
	if cfg.LLM.Embed.BaseURL != "" || cfg.LLM.Embed.APIKey != "" {
		t.Errorf("expected empty embed base_url/api_key, got %q/%q", cfg.LLM.Embed.BaseURL, cfg.LLM.Embed.APIKey)
	}
}
