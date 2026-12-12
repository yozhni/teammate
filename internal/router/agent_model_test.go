package router

import (
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

func TestAgentChatConfig(t *testing.T) {
	tests := []struct {
		name      string
		chat      string
		agent     string
		wantModel string
	}{
		{"separate agent model", "qwen2.5-coder:7b", "qwen2.5:3b", "qwen2.5:3b"},
		{"empty agent model uses chat model", "qwen2.5-coder:7b", "", "qwen2.5-coder:7b"},
		{"same agent model uses chat model", "qwen2.5:3b", "qwen2.5:3b", "qwen2.5:3b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.LLM.ChatModel = tt.chat
			cfg.LLM.AgentModel = tt.agent

			got := agentChatConfig(cfg)
			if got.LLM.ChatModel != tt.wantModel {
				t.Errorf("model = %q, want %q", got.LLM.ChatModel, tt.wantModel)
			}
			if got == cfg {
				t.Error("agentChatConfig returned the input config instead of a copy")
			}
			if cfg.LLM.ChatModel != tt.chat {
				t.Errorf("original config changed: %q", cfg.LLM.ChatModel)
			}
		})
	}
}

// TestAgentChatConfigAppliesModelTimeout verifies agent.model_timeout reaches
// the multi-step agent, not only the feature CLI.
func TestAgentChatConfigAppliesModelTimeout(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agent.ModelTimeout = "90s"

	got := agentChatConfig(cfg)
	timeout, err := time.ParseDuration(got.LLM.ChatTimeout)
	if err != nil || timeout != 90*time.Second {
		t.Fatalf("agent chat timeout = %q (%v), want 90s", got.LLM.ChatTimeout, err)
	}
	if cfg.LLM.ChatTimeout == got.LLM.ChatTimeout {
		t.Fatal("agentChatConfig mutated the input config")
	}
}

func TestDefaultAgentModelIsSmallerChatModel(t *testing.T) {
	cfg := config.DefaultConfig()
	if cfg.LLM.AgentModel != "qwen2.5:3b" {
		t.Errorf("default agent_model = %q, want qwen2.5:3b", cfg.LLM.AgentModel)
	}
	if got := agentChatConfig(cfg); got.LLM.ChatModel != "qwen2.5:3b" {
		t.Errorf("agent model = %q, want qwen2.5:3b", got.LLM.ChatModel)
	}
}
