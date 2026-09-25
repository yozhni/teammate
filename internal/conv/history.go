// Package conv manages conversation history for `teammate query` sessions.
// Sessions are stored as JSON under <root>/.teammate/sessions/<name>.json.
package conv

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yozhni/teammate/internal/types"
)

// MaxSessionFileSize bounds the session file read to avoid memory exhaustion.
const MaxSessionFileSize = 1 << 20 // 1MB

// sessionsDir is the project-local directory holding session files.
const sessionsDir = ".teammate/sessions"

// History is an ordered list of chat messages for a session.
type History struct {
	Messages []types.Message `json:"messages"`
}

// SessionPath returns the file path for a named session under root.
// The name must not contain path separators or traversal sequences.
func SessionPath(root, name string) (string, error) {
	if name == "" {
		return "", errors.New("empty session name")
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid session name %q", name)
	}
	return filepath.Join(root, sessionsDir, name+".json"), nil
}

// Load reads a session from path. A missing file returns an empty history.
func Load(path string) (*History, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &History{}, nil
		}
		return nil, fmt.Errorf("stat session: %w", err)
	}
	if info.Size() > MaxSessionFileSize {
		return nil, fmt.Errorf("session file too large: %d bytes", info.Size())
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read session: %w", err)
	}
	h := &History{}
	if err := json.Unmarshal(data, h); err != nil {
		return nil, fmt.Errorf("parse session: %w", err)
	}
	return h, nil
}

// Save writes the session to path atomically.
func (h *History) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create sessions dir: %w", err)
	}
	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write session: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace session: %w", err)
	}
	return nil
}

// Append adds a user/assistant turn to the history.
func (h *History) Append(user, assistant string) {
	h.Messages = append(h.Messages,
		types.Message{Role: "user", Content: user},
		types.Message{Role: "assistant", Content: assistant},
	)
}

// Clear removes all messages.
func (h *History) Clear() {
	h.Messages = nil
}

// Trim keeps at most maxTurns recent user/assistant turns. A non-positive
// maxTurns leaves the history unchanged.
func (h *History) Trim(maxTurns int) {
	if maxTurns <= 0 {
		return
	}
	max := maxTurns * 2
	if len(h.Messages) > max {
		h.Messages = h.Messages[len(h.Messages)-max:]
	}
}
