package index

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yozhni/teammate/internal/stack"
)

// stackFileName is the file the detected project stack is persisted to,
// relative to the index directory.
const stackFileName = "stack.json"

// maxStackFileSize bounds the stack file read to avoid memory exhaustion.
const maxStackFileSize = 1 << 20 // 1MB

// StackFilePath returns the path to the persisted stack file for an index directory.
func StackFilePath(indexPath string) string {
	return filepath.Join(indexPath, stackFileName)
}

// SaveStack writes the detected stack to the given file path.
func SaveStack(path string, s *stack.Stack) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create index directory: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal stack: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write stack: %w", err)
	}
	return nil
}

// LoadStack reads the stack from the given file path. A missing file returns
// an empty stack and no error, so queries still work before the first index.
func LoadStack(path string) (*stack.Stack, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &stack.Stack{}, nil
		}
		return nil, fmt.Errorf("stat stack: %w", err)
	}
	if info.Size() > maxStackFileSize {
		return nil, fmt.Errorf("stack file too large: %d bytes", info.Size())
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read stack: %w", err)
	}

	s := &stack.Stack{}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("parse stack: %w", err)
	}
	return s, nil
}

// loadStackSummary returns the stack summary for an index directory, or an
// empty string when the stack is unavailable or unreadable.
func loadStackSummary(indexPath string) string {
	s, err := LoadStack(StackFilePath(indexPath))
	if err != nil {
		return ""
	}
	return s.Summary
}
