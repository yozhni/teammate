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

// TestDefaultConfig_LatencyBudgets verifies the embedded latency test budgets.
func TestDefaultConfig_LatencyBudgets(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Latency.WarmLoad != "2s" {
		t.Errorf("expected warm_load 2s, got %q", cfg.Latency.WarmLoad)
	}
	if cfg.Latency.Eval != "10s" {
		t.Errorf("expected eval 10s, got %q", cfg.Latency.Eval)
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
