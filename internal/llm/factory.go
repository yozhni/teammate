package llm

import (
	"fmt"
	"os"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// Provider identifiers supported by CreateChatClient/CreateEmbedClient.
const (
	ProviderOllama       = "ollama"        // local, default
	ProviderGoogle       = "google"        // Google (OpenAI-compatible endpoint)
	ProviderOpenCode     = "opencode"      // opencode.ai
	ProviderOpenAI       = "openai"        // OpenAI
	ProviderOpenAICompat = "openai_compat" // any OpenAI-compatible endpoint (base_url required)
)

// genericKeyEnv is checked for any hosted provider before provider-specific vars.
const genericKeyEnv = "TEAMMATE_API_KEY"

// providerPreset describes a hosted OpenAI-compatible endpoint. The base URL
// includes the API version; the client appends "/chat/completions" etc.
type providerPreset struct {
	baseURL string
	keyEnvs []string
}

// providerPresets maps hosted providers to their default endpoint and env vars.
// Override the endpoint via llm.base_url (or llm.embed.base_url).
var providerPresets = map[string]providerPreset{
	ProviderGoogle: {
		baseURL: "https://generativelanguage.googleapis.com/v1beta/openai",
		keyEnvs: []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"},
	},
	ProviderOpenCode: {
		baseURL: "https://opencode.ai/v1",
		keyEnvs: []string{"OPENCODE_API_KEY"},
	},
	ProviderOpenAI: {
		baseURL: "https://api.openai.com/v1",
		keyEnvs: []string{"OPENAI_API_KEY"},
	},
}

// CreateChatClient builds the chat LLM client from config.
func CreateChatClient(cfg *config.Config, numCtx int) (LLMClient, error) {
	return newClient(clientSpec{
		provider:  cfg.LLM.Provider,
		model:     cfg.LLM.ChatModel,
		baseURL:   resolveBaseURL(cfg.LLM.Provider, cfg.LLM.BaseURL, cfg.LLM.OllamaURL),
		apiKey:    cfg.LLM.APIKey,
		timeout:   parseTimeout(cfg.LLM.ChatTimeout, 45*time.Second),
		keepAlive: cfg.LLM.KeepAlive,
		numCtx:    numCtx,
	})
}

// CreateEmbedClient builds the embedding LLM client from config. Embeddings
// default to local Ollama (hybrid), even when chat is hosted, unless
// llm.embed.provider explicitly overrides the provider. Local embeddings use
// ollama_url (or llm.embed.base_url), never the chat provider's llm.base_url.
func CreateEmbedClient(cfg *config.Config) (LLMClient, error) {
	provider := cfg.LLM.Embed.Provider
	if provider == "" {
		provider = ProviderOllama
	}
	return newClient(clientSpec{
		provider: provider,
		model:    firstNonEmpty(cfg.LLM.Embed.Model, cfg.LLM.Model),
		baseURL:  resolveBaseURL(provider, cfg.LLM.Embed.BaseURL, cfg.LLM.OllamaURL),
		apiKey:   firstNonEmpty(cfg.LLM.Embed.APIKey, cfg.LLM.APIKey),
		timeout:  parseTimeout(cfg.LLM.EmbedTimeout, 5*time.Minute),
	})
}

// clientSpec describes a client to construct.
type clientSpec struct {
	provider  string
	model     string
	baseURL   string
	apiKey    string
	timeout   time.Duration
	keepAlive string
	numCtx    int
}

// newClient constructs an LLMClient for the given spec.
func newClient(spec clientSpec) (LLMClient, error) {
	provider := spec.provider
	if provider == "" || provider == ProviderOllama {
		return CreateOllamaClient(spec.model, spec.baseURL, spec.timeout, spec.keepAlive, spec.numCtx), nil
	}

	baseURL := spec.baseURL
	var keyEnvs []string
	if provider == ProviderOpenAICompat {
		if baseURL == "" {
			return nil, fmt.Errorf("llm provider %q requires llm.base_url", provider)
		}
	} else {
		preset, ok := providerPresets[provider]
		if !ok {
			return nil, fmt.Errorf("unknown llm provider %q", provider)
		}
		if baseURL == "" {
			baseURL = preset.baseURL
		}
		keyEnvs = preset.keyEnvs
	}

	return CreateOpenAICompatClient(spec.model, baseURL, resolveAPIKey(spec.apiKey, keyEnvs), spec.timeout), nil
}

// resolveBaseURL returns the provider endpoint. For Ollama it falls back to the
// configured Ollama URL; for hosted providers an empty result means "use the
// preset default".
func resolveBaseURL(provider, baseURL, ollamaURL string) string {
	if provider == "" || provider == ProviderOllama {
		if baseURL != "" {
			return baseURL
		}
		return ollamaURL
	}
	return baseURL
}

// resolveAPIKey resolves a hosted provider key: config value, then the generic
// TEAMMATE_API_KEY, then the provider-standard environment variables.
func resolveAPIKey(configKey string, providerEnvs []string) string {
	if configKey != "" {
		return configKey
	}
	if v := os.Getenv(genericKeyEnv); v != "" {
		return v
	}
	for _, env := range providerEnvs {
		if v := os.Getenv(env); v != "" {
			return v
		}
	}
	return ""
}

// parseTimeout parses a duration string, returning fallback when empty/invalid.
func parseTimeout(value string, fallback time.Duration) time.Duration {
	if value == "" {
		return fallback
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

// firstNonEmpty returns the first non-empty string.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
