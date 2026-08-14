package llm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PromptLoader loads prompt templates from external files.
type PromptLoader struct {
	dir string
}

// CreatePromptLoader creates a PromptLoader for the given directory.
func CreatePromptLoader(dir string) *PromptLoader {
	return &PromptLoader{dir: dir}
}

// Load reads a prompt template by name (without .md extension).
func (p *PromptLoader) Load(name string) (string, error) {
	path := filepath.Join(p.dir, name+".md")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read prompt %s: %w", name, err)
	}
	return string(data), nil
}

// LoadWithVars loads a prompt template and replaces {variable} placeholders.
func (p *PromptLoader) LoadWithVars(name string, vars map[string]string) (string, error) {
	template, err := p.Load(name)
	if err != nil {
		return "", err
	}
	for k, v := range vars {
		template = strings.ReplaceAll(template, "{"+k+"}", v)
	}
	return template, nil
}
