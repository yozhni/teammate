package router

import (
	"testing"

	"github.com/yozhni/teammate/internal/config"
)

func TestAgentChatConfig(t *testing.T) {
	tests := []struct {
		name      string
		chat      string
		agent     string
		wantModel string
		wantSame  bool
	}{
		{"separate agent model", "qwen2.5-coder:7b", "qwen2.5:3b", "qwen2.5:3b", false},
		{"empty agent model uses chat model", "qwen2.5-coder:7b", "", "qwen2.5-coder:7b", true},
		{"same agent model uses chat model", "qwen2.5:3b", "qwen2.5:3b", "qwen2.5:3b", true},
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
			if (got == cfg) != tt.wantSame {
				t.Errorf("same config pointer = %v, want %v", got == cfg, tt.wantSame)
			}
			if cfg.LLM.ChatModel != tt.chat {
				t.Errorf("original config changed: %q", cfg.LLM.ChatModel)
			}
		})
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
