//go:build !ollama_sdk

package llm

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/types"
)

// TestOllama_CloseErrorReported verifies that a body close error is surfaced
// from the custom Ollama client's Chat call.
func TestOllama_CloseErrorReported(t *testing.T) {
	closeErr := errors.New("body close failed")
	okBody := `{"message":{"role":"assistant","content":"hi"},"done":true}`

	c := &ollamaClient{
		model:        "m",
		baseURL:      "http://fake",
		httpClient:   fakeHTTPClient(http.StatusOK, fakeBody{Reader: strings.NewReader(okBody), closeErr: closeErr}),
		streamClient: fakeHTTPClient(http.StatusOK, fakeBody{Reader: strings.NewReader(""), closeErr: closeErr}),
	}

	if _, err := c.Chat(context.Background(), []types.Message{{Role: "user", Content: "x"}}, nil); !errors.Is(err, closeErr) {
		t.Errorf("Chat err = %v, want close error reported", err)
	}
}
