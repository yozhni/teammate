//go:build !ollama_sdk

package llm

import "testing"

// TestOllamaClientInterface verifies any implementation satisfies the interface.
func TestOllamaClientInterface(t *testing.T) {
	// This line fails at compile time if ollamaClient doesn't implement OllamaClient
	var _ OllamaClient = (*ollamaClient)(nil)
}
