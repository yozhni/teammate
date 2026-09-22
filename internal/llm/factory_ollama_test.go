//go:build !ollama_sdk

package llm

import (
	"testing"

	"github.com/yozhni/teammate/internal/config"
)

// TestCreateEmbedClient_HybridUsesOllamaURL verifies local (hybrid) embeddings
// use ollama_url, NOT the chat provider's base_url. Uses the concrete custom
// client to inspect the endpoint, so it is guarded to the default build (the
// SDK build has no baseURL field).
func TestCreateEmbedClient_HybridUsesOllamaURL(t *testing.T) {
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
