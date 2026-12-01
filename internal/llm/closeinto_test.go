package llm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/types"
)

type fakeBody struct {
	io.Reader
	closeErr error
}

func (b fakeBody) Close() error { return b.closeErr }

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fakeHTTPClient(status int, body io.ReadCloser) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: body, Header: make(http.Header)}, nil
	})}
}

func TestCloseInto(t *testing.T) {
	closeErr := errors.New("close failed")
	existing := errors.New("existing failure")

	tests := []struct {
		name     string
		err      error
		closeErr error
		wantErrs []error
	}{
		{"no errors", nil, nil, nil},
		{"close error only", nil, closeErr, []error{closeErr}},
		{"existing error only", existing, nil, []error{existing}},
		{"both errors", existing, closeErr, []error{existing, closeErr}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.err
			closeInto(&err, fakeBody{Reader: strings.NewReader(""), closeErr: tt.closeErr})

			if len(tt.wantErrs) == 0 {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				return
			}
			for _, want := range tt.wantErrs {
				if !errors.Is(err, want) {
					t.Errorf("err = %v, want it to wrap %v", err, want)
				}
			}
		})
	}
}

func TestOpenAICompat_CloseErrorReported(t *testing.T) {
	closeErr := errors.New("body close failed")
	okBody := `{"choices":[{"message":{"content":"hi"},"finish_reason":"stop"}]}`
	msgs := []types.Message{{Role: "user", Content: "x"}}

	c := &openAICompatClient{
		model:        "m",
		baseURL:      "http://fake",
		httpClient:   fakeHTTPClient(http.StatusOK, fakeBody{Reader: strings.NewReader(okBody), closeErr: closeErr}),
		streamClient: fakeHTTPClient(http.StatusOK, fakeBody{Reader: strings.NewReader(""), closeErr: closeErr}),
	}

	if _, err := c.Chat(context.Background(), msgs, nil); !errors.Is(err, closeErr) {
		t.Errorf("Chat err = %v, want close error reported", err)
	}
	err := c.ChatStream(context.Background(), msgs, nil, func(ChatResponse) bool { return true })
	if !errors.Is(err, closeErr) {
		t.Errorf("ChatStream err = %v, want close error reported", err)
	}
}

func TestOpenAICompat_ErrorBodyReadFailureReported(t *testing.T) {
	readErr := errors.New("body read failed")
	msgs := []types.Message{{Role: "user", Content: "x"}}

	c := &openAICompatClient{
		model:        "m",
		baseURL:      "http://fake",
		httpClient:   fakeHTTPClient(http.StatusInternalServerError, io.NopCloser(failingReader{err: readErr})),
		streamClient: fakeHTTPClient(http.StatusInternalServerError, io.NopCloser(failingReader{err: readErr})),
	}

	if _, err := c.Chat(context.Background(), msgs, nil); !errors.Is(err, readErr) {
		t.Errorf("Chat err = %v, want read failure reported", err)
	}
	err := c.ChatStream(context.Background(), msgs, nil, func(ChatResponse) bool { return true })
	if !errors.Is(err, readErr) || !strings.Contains(err.Error(), "status 500") {
		t.Errorf("ChatStream err = %v, want status 500 error wrapping read failure", err)
	}
}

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
