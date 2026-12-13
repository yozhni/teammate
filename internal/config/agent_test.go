package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeConfig writes a temporary config file for Load tests.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestDefaultAgentConfig verifies the embedded agent defaults are the safe mode.
func TestDefaultAgentConfig(t *testing.T) {
	cfg := DefaultConfig()
	agent := cfg.Agent

	if agent.Edits != EditsAsk {
		t.Errorf("edits = %q, want %q", agent.Edits, EditsAsk)
	}
	if agent.Plan != PlanManual {
		t.Errorf("plan = %q, want %q", agent.Plan, PlanManual)
	}
	if agent.Sandbox != SandboxNone {
		t.Errorf("sandbox = %q, want %q", agent.Sandbox, SandboxNone)
	}
	if agent.Git.Commit != GitManual || agent.Git.Push != GitManual {
		t.Errorf("git policy = %q/%q, want manual/manual", agent.Git.Commit, agent.Git.Push)
	}
	if agent.Git.Remote != "origin" {
		t.Errorf("git remote = %q, want origin", agent.Git.Remote)
	}
	if agent.MaxFiles != 20 || agent.MaxSteps != 40 || agent.BudgetMinutes != 30 {
		t.Errorf("budgets = %d/%d/%d, want 20/40/30", agent.MaxFiles, agent.MaxSteps, agent.BudgetMinutes)
	}
	if agent.ModelTimeout != "3m" {
		t.Errorf("model timeout = %q, want 3m", agent.ModelTimeout)
	}
}

// TestAgentConfig_Overrides verifies every agent key merges from a user file.
func TestAgentConfig_Overrides(t *testing.T) {
	path := writeConfig(t, `
agent:
  edits: allow
  test_command: "go test ./..."
  test_timeout: "90s"
  model_timeout: "2m"
  sandbox: docker
  sandbox_image: "golang:1.26"
  sandbox_module_cache: "/tmp/gomodcache"
  plan: auto
  git:
    commit: on_green
    push: auto
    remote: upstream
  max_files: 5
  max_steps: 12
  budget_minutes: 7
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	agent := cfg.Agent
	if agent.Edits != EditsAllow || agent.Plan != PlanAuto || agent.Sandbox != SandboxDocker {
		t.Errorf("modes = %q/%q/%q", agent.Edits, agent.Plan, agent.Sandbox)
	}
	if agent.TestCommand != "go test ./..." || agent.TestTimeout != "90s" || agent.ModelTimeout != "2m" {
		t.Errorf("test settings = %q/%q/%q", agent.TestCommand, agent.TestTimeout, agent.ModelTimeout)
	}
	if agent.SandboxImage != "golang:1.26" {
		t.Errorf("sandbox image = %q", agent.SandboxImage)
	}
	if agent.SandboxModuleCache != "/tmp/gomodcache" {
		t.Errorf("sandbox module cache = %q", agent.SandboxModuleCache)
	}
	if agent.Git.Commit != GitOnGreen || agent.Git.Push != GitAuto || agent.Git.Remote != "upstream" {
		t.Errorf("git = %q/%q/%q", agent.Git.Commit, agent.Git.Push, agent.Git.Remote)
	}
	if agent.MaxFiles != 5 || agent.MaxSteps != 12 || agent.BudgetMinutes != 7 {
		t.Errorf("budgets = %d/%d/%d", agent.MaxFiles, agent.MaxSteps, agent.BudgetMinutes)
	}
}

// TestAgentConfig_Invalid verifies unsafe or meaningless settings are rejected.
func TestAgentConfig_Invalid(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"edits", "agent:\n  edits: yes\n", "agent.edits"},
		{"plan", "agent:\n  plan: sometimes\n", "agent.plan"},
		{"sandbox", "agent:\n  sandbox: podman\n", "agent.sandbox"},
		{"commit", "agent:\n  git:\n    commit: always\n", "agent.git.commit"},
		{"push", "agent:\n  git:\n    push: sometimes\n", "agent.git.push"},
		{"docker image", "agent:\n  sandbox: docker\n", "agent.sandbox_image"},
		{"relative module cache", "agent:\n  sandbox_module_cache: pkg/mod\n", "agent.sandbox_module_cache"},
		{"timeout parse", "agent:\n  test_timeout: soon\n", "agent.test_timeout"},
		{"timeout zero", "agent:\n  test_timeout: 0s\n", "agent.test_timeout"},
		{"model timeout parse", "agent:\n  model_timeout: soon\n", "agent.model_timeout"},
		{"model timeout zero", "agent:\n  model_timeout: 0s\n", "agent.model_timeout"},
		{"negative budget", "agent:\n  max_files: -1\n", "budgets"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeConfig(t, tt.body))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

// TestAgentConfig_EmptyValuesNormalise verifies empty values fall back to the
// safe defaults instead of becoming an invalid mode.
func TestAgentConfig_EmptyValuesNormalise(t *testing.T) {
	path := writeConfig(t, "agent:\n  edits: \"\"\n  plan: \"\"\n  sandbox: \"\"\n  git:\n    commit: \"\"\n    push: \"\"\n    remote: \"\"\n")

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	agent := cfg.Agent
	if agent.Edits != EditsAsk || agent.Plan != PlanManual || agent.Sandbox != SandboxNone {
		t.Errorf("modes = %q/%q/%q", agent.Edits, agent.Plan, agent.Sandbox)
	}
	if agent.Git.Commit != GitManual || agent.Git.Push != GitManual || agent.Git.Remote != "origin" {
		t.Errorf("git = %q/%q/%q", agent.Git.Commit, agent.Git.Push, agent.Git.Remote)
	}
}

// TestTestTimeoutDuration verifies the default and a parsed override.
func TestTestTimeoutDuration(t *testing.T) {
	defaults, err := (AgentConfig{}).TestTimeoutDuration()
	if err != nil {
		t.Fatal(err)
	}
	if defaults != 5*time.Minute {
		t.Errorf("default timeout = %v, want 5m", defaults)
	}

	override, err := (AgentConfig{TestTimeout: "90s"}).TestTimeoutDuration()
	if err != nil {
		t.Fatal(err)
	}
	if override != 90*time.Second {
		t.Errorf("override timeout = %v, want 90s", override)
	}
}

// TestEffectiveAgentModel verifies the agent model falls back to the chat model
// and that an explicit agent model wins.
func TestEffectiveAgentModel(t *testing.T) {
	tests := []struct {
		name  string
		agent string
		chat  string
		want  string
	}{
		{name: "explicit agent model", agent: "qwen2.5:3b", chat: "qwen2.5-coder:7b", want: "qwen2.5:3b"},
		{name: "falls back to chat model", chat: "qwen2.5-coder:7b", want: "qwen2.5-coder:7b"},
		{name: "empty", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := LLMConfig{AgentModel: tt.agent, ChatModel: tt.chat}
			if got := cfg.EffectiveAgentModel(); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
