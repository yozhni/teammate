//go:build !ollama_sdk

package llm

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// probeCloser records the stream error visible at the moment the body is closed.
type probeCloser struct {
	reader          *idleTimeoutReader
	closeErr        error
	seenDuringClose error
}

func (p *probeCloser) Read([]byte) (int, error) { return 0, io.EOF }

func (p *probeCloser) Close() error {
	p.seenDuringClose = p.reader.failure()
	return p.closeErr
}

func TestIdleTimeoutReader_StallMessageIsExact(t *testing.T) {
	r := newIdleTimeoutReader(strings.NewReader(""), 2*time.Second)
	defer r.stop()
	r.stall()

	want := "no response from ollama within 2s (connection stalled)"
	if got := r.failure(); got == nil || got.Error() != want {
		t.Fatalf("failure() = %v, want %q", got, want)
	}
}

func TestIdleTimeoutReader_StallErrorSetBeforeClose(t *testing.T) {
	p := &probeCloser{}
	r := newIdleTimeoutReader(p, time.Hour)
	defer r.stop()
	p.reader = r
	r.stall()

	if p.seenDuringClose == nil {
		t.Fatal("stall error was nil while the body was being closed")
	}
}

func TestIdleTimeoutReader_StallJoinsCloseError(t *testing.T) {
	closeErr := errors.New("body close failed")
	p := &probeCloser{closeErr: closeErr}
	r := newIdleTimeoutReader(p, time.Hour)
	defer r.stop()
	p.reader = r
	r.stall()

	err := r.failure()
	if err == nil || !strings.Contains(err.Error(), "no response from ollama") {
		t.Fatalf("failure() = %v, want stall message", err)
	}
	if !errors.Is(err, closeErr) {
		t.Errorf("failure() = %v, want close error joined", err)
	}
}
