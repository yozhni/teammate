package docs

import (
	"regexp"
	"strings"
)

func init() {
	Register(&EnvCollector{})
}

// EnvCollector extracts environment variable names and their documented
// purpose from .env files. Values are intentionally omitted from chunks to
// avoid indexing secrets into the vector/BM25 stores.
type EnvCollector struct{}

// Name returns the collector identifier for environment variable files.
func (c *EnvCollector) Name() string { return "env" }

// Extensions returns the file extensions handled by the EnvCollector.
func (c *EnvCollector) Extensions() []string {
	return []string{".env", ".env.example", ".env.local", ".env.dev", ".env.prod", ".env.test"}
}

// envVarRegex matches "KEY=VALUE" lines. The KEY is captured; the value is
// discarded to avoid leaking secrets into the index.
var envVarRegex = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=`)

// Collect extracts env variable names from a .env file.
func (c *EnvCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	skip := func(line string) bool {
		trimmed := strings.TrimSpace(line)
		return trimmed == "" || strings.HasPrefix(trimmed, "#")
	}
	rule := LineRule{
		Name:      "env-var",
		Match:     envVarRegex,
		ChunkType: "doc_config",
		Build: func(path string, line int, sub []string) (DocChunk, bool) {
			key := sub[1]
			return DocChunk{
				Source:    path,
				ChunkType: "doc_config",
				Name:      key,
				Content:   key,
				LineStart: line,
				LineEnd:   line,
				Metadata: map[string]string{
					"config_type": "env_var",
					"key":         key,
				},
			}, true
		},
	}
	return collectLineChunks(path, content, skip, rule), nil
}
