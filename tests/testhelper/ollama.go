package testhelper

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os/exec"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// ollamaURL returns the Ollama API base URL from config.
// Falls back to default if config cannot be loaded.
func ollamaURL() string {
	cfg, err := config.Load(config.FindConfigFile("."))
	if err != nil || cfg == nil {
		return "http://localhost:11434"
	}
	if cfg.LLM.OllamaURL == "" {
		return "http://localhost:11434"
	}
	return cfg.LLM.OllamaURL
}

// OllamaInstalled reports whether the ollama binary is available on PATH.
func OllamaInstalled() bool {
	_, err := exec.LookPath("ollama")
	return err == nil
}

// OllamaRunning reports whether an Ollama server is reachable.
func OllamaRunning() bool {
	client := &http.Client{Timeout: 1 * time.Second}
	resp, err := client.Get(ollamaURL() + "/api/version")
	if err != nil {
		return false
	}
	resp.Body.Close() //nolint:errcheck // cleanup in test helper
	return resp.StatusCode == 200
}

// StartOllama launches an Ollama server and waits until it is ready.
func StartOllama(t *testing.T) {
	t.Helper()

	if !OllamaInstalled() {
		t.Skip("Ollama not installed, skipping test")
	}

	if OllamaRunning() {
		t.Log("Ollama already running")
		return
	}

	t.Log("Starting Ollama...")
	cmd := exec.Command("ollama", "serve")
	if err := cmd.Start(); err != nil {
		t.Fatalf("failed to start Ollama: %v", err)
	}

	for i := 0; i < 30; i++ {
		if OllamaRunning() {
			t.Log("Ollama started")
			return
		}
		time.Sleep(500 * time.Millisecond)
	}

	t.Fatal("Ollama did not start within 15 seconds")
}

// PullModel downloads the specified model from the Ollama registry.
func PullModel(t *testing.T, model string) {
	t.Helper()

	t.Logf("Pulling model %s...", model)
	cmd := exec.Command("ollama", "pull", model)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to pull model %s: %v", model, err)
	}
	t.Logf("Model pulled: %s", model)
}

type showRequest struct {
	Model string `json:"model"`
}

// modelExists checks if a specific model is available in Ollama.
func modelExists(model string) bool {
	body, err := json.Marshal(showRequest{Model: model})
	if err != nil {
		return false
	}
	resp, err := http.Post(ollamaURL()+"/api/show", "application/json", bytes.NewReader(body))
	if err != nil {
		return false
	}
	defer resp.Body.Close() //nolint:errcheck // cleanup in test helper
	return resp.StatusCode == 200
}

// EnsureModel verifies the model is available and pulls it if missing.
func EnsureModel(t *testing.T, model string) {
	t.Helper()

	if !OllamaRunning() {
		t.Fatal("Ollama is not running")
	}

	if !modelExists(model) {
		PullModel(t, model)
	}
}

// StopOllama terminates the running Ollama server process.
func StopOllama(t *testing.T) {
	t.Helper()

	if !OllamaRunning() {
		return
	}

	t.Log("Stopping Ollama...")
	cmd := exec.Command("pkill", "ollama")
	if err := cmd.Run(); err != nil {
		t.Logf("warning: failed to stop ollama: %v", err)
	}
	time.Sleep(1 * time.Second)
}
