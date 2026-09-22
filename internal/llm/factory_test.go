package llm

import (
	"testing"

	"github.com/yozhni/teammate/internal/config"
)

func TestCreateChatClient_DefaultsToOllama(t *testing.T) {
	cfg := &config.Config{}
	cfg.LLM.OllamaURL = "http://localhost:11434"

	client, err := CreateChatClient(cfg, 0)
	if err != nil {
		t.Fatalf("CreateChatClient: %v", err)
	}
	if _, ok := client.(*ollamaClient); !ok {
		t.Errorf("expected *ollamaClient, got %T", client)
	}
}

func TestCreateChatClient_GooglePreset(t *testing.T) {
	cfg := &config.Config{}
	cfg.LLM.Provider = ProviderGoogle
	cfg.LLM.ChatModel = "gemini-2.0-flash"

	client, err := CreateChatClient(cfg, 0)
	if err != nil {
		t.Fatalf("CreateChatClient: %v", err)
	}
	oa, ok := client.(*openAICompatClient)
	if !ok {
		t.Fatalf("expected *openAICompatClient, got %T", client)
	}
	if oa.baseURL != providerPresets[ProviderGoogle].baseURL {
		t.Errorf("baseURL = %q, want preset %q", oa.baseURL, providerPresets[ProviderGoogle].baseURL)
	}
}

func TestCreateChatClient_UnknownProvider(t *testing.T) {
	cfg := &config.Config{}
	cfg.LLM.Provider = "does-not-exist"
	if _, err := CreateChatClient(cfg, 0); err == nil {
		t.Error("expected error for unknown provider")
	}
}

func TestCreateChatClient_OpenAICompatRequiresBaseURL(t *testing.T) {
	cfg := &config.Config{}
	cfg.LLM.Provider = ProviderOpenAICompat
	if _, err := CreateChatClient(cfg, 0); err == nil {
		t.Error("expected error for openai_compat without base_url")
	}
}

func TestCreateEmbedClient_HybridDefaultsToLocal(t *testing.T) {
	// Chat is hosted, but embeddings must stay local Ollama by default — and
	// must use ollama_url, NOT the chat provider's base_url.
	cfg := &config.Config{}
	cfg.LLM.Provider = ProviderGoogle
	cfg.LLM.BaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
	cfg.LLM.OllamaURL = "http://localhost:11434"

	client, err := CreateEmbedClient(cfg)
	if err != nil {
		t.Fatalf("CreateEmbedClient: %v", err)
	}
	oc, ok := client.(*ollamaClient)
	if !ok {
		t.Fatalf("expected local *ollamaClient for hybrid default, got %T", client)
	}
	if oc.baseURL != "http://localhost:11434" {
		t.Errorf("embed baseURL = %q, want local ollama URL (not the chat base_url)", oc.baseURL)
	}
}

func TestCreateEmbedClient_HostedOverride(t *testing.T) {
	cfg := &config.Config{}
	cfg.LLM.Provider = ProviderOllama
	cfg.LLM.Embed.Provider = ProviderGoogle
	cfg.LLM.Embed.Model = "text-embedding-004"

	client, err := CreateEmbedClient(cfg)
	if err != nil {
		t.Fatalf("CreateEmbedClient: %v", err)
	}
	if _, ok := client.(*openAICompatClient); !ok {
		t.Errorf("expected hosted *openAICompatClient, got %T", client)
	}
}

func TestResolveAPIKey_Precedence(t *testing.T) {
	t.Setenv("TEAMMATE_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "env-openai")

	// Config wins.
	if got := resolveAPIKey("cfg", []string{"OPENAI_API_KEY"}); got != "cfg" {
		t.Errorf("config key = %q, want cfg", got)
	}
	// Provider env when no config key.
	if got := resolveAPIKey("", []string{"OPENAI_API_KEY"}); got != "env-openai" {
		t.Errorf("provider env key = %q, want env-openai", got)
	}
	// Generic env beats provider env.
	t.Setenv("TEAMMATE_API_KEY", "generic")
	if got := resolveAPIKey("", []string{"OPENAI_API_KEY"}); got != "generic" {
		t.Errorf("generic env key = %q, want generic", got)
	}
	// None set.
	t.Setenv("TEAMMATE_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	if got := resolveAPIKey("", []string{"OPENAI_API_KEY"}); got != "" {
		t.Errorf("empty key = %q, want empty", got)
	}
}

func TestParseTimeout(t *testing.T) {
	if got := parseTimeout("", 5); got != 5 {
		t.Errorf("empty = %v, want 5", got)
	}
	if got := parseTimeout("not-a-duration", 5); got != 5 {
		t.Errorf("invalid = %v, want 5", got)
	}
	if got := parseTimeout("2s", 0).Seconds(); got != 2 {
		t.Errorf("2s = %v, want 2", got)
	}
}
