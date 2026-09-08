package docs

import (
	"regexp"
	"strings"
)

// LineRule extracts a DocChunk from a single line of a config file.
// Each collector builds a set of ordered LineRules; the first rule whose
// Match regexp matches a line produces the chunk for that line.
type LineRule struct {
	// Name identifies the rule (used for diagnostics and tests).
	Name string

	// Match is the regexp that must match the line. Captured groups are
	// passed to Build (sub[0] is the full match).
	Match *regexp.Regexp

	// ChunkType is set on the emitted chunk. If empty, defaults to "doc_config".
	ChunkType string

	// Meta is merged into each chunk's metadata (Build output wins on conflict).
	Meta map[string]string

	// Build constructs the chunk from the matched line. Return ok=false to
	// skip the line (e.g. a target that should be excluded). If Build is nil,
	// a default chunk is produced using the first capture as Name and the
	// trimmed line as Content.
	Build func(path string, line int, sub []string) (DocChunk, bool)
}

// LineCollector is a DataCollector that collects chunks from line-oriented
// config files by applying an ordered set of LineRules.
type LineCollector struct {
	name  string
	exts  []string
	skip  func(line string) bool
	rules []LineRule
}

// NewLineCollector creates a LineCollector with the given rules.
// skip is an optional predicate that returns true for lines to ignore
// (e.g. blank lines or comments); nil means no lines are skipped.
func NewLineCollector(name string, exts []string, skip func(line string) bool, rules ...LineRule) *LineCollector {
	return &LineCollector{name: name, exts: exts, skip: skip, rules: rules}
}

// Name returns the collector identifier.
func (c *LineCollector) Name() string { return c.name }

// Extensions returns the file extensions handled by this collector.
func (c *LineCollector) Extensions() []string { return c.exts }

// Collect processes a line-oriented file and returns extracted chunks.
func (c *LineCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	return collectLineChunks(path, content, c.skip, c.rules...), nil
}

// collectLineChunks splits content into lines and produces a chunk for every
// line matching a rule. It is the shared engine used by line-based collectors.
func collectLineChunks(path string, content []byte, skip func(line string) bool, rules ...LineRule) []DocChunk {
	lines := strings.Split(string(content), "\n")
	var chunks []DocChunk

	for i, line := range lines {
		line = strings.TrimSpace(line)
		if skip != nil && skip(line) {
			continue
		}

		if chunk, ok := matchLine(path, i+1, line, rules); ok {
			chunks = append(chunks, chunk)
		}
	}

	return chunks
}

// matchLine finds the first rule matching line and builds a chunk. The second
// return value reports whether a chunk was produced.
func matchLine(path string, line int, text string, rules []LineRule) (DocChunk, bool) {
	for _, rule := range rules {
		if rule.Match == nil {
			continue
		}

		sub := rule.Match.FindStringSubmatch(text)
		if sub == nil {
			continue
		}

		chunk := defaultChunk(path, line, sub)
		if rule.Build != nil {
			var ok bool
			chunk, ok = rule.Build(path, line, sub)
			if !ok {
				return DocChunk{}, false
			}
		}

		applyRuleDefaults(&chunk, rule)
		return chunk, true
	}

	return DocChunk{}, false
}

// applyRuleDefaults fills in the chunk type and merges rule metadata into a chunk.
func applyRuleDefaults(chunk *DocChunk, rule LineRule) {
	if chunk.ChunkType == "" {
		chunk.ChunkType = rule.ChunkType
	}
	if chunk.ChunkType == "" {
		chunk.ChunkType = "doc_config"
	}

	if chunk.Metadata == nil {
		chunk.Metadata = make(map[string]string)
	}
	for k, v := range rule.Meta {
		if _, exists := chunk.Metadata[k]; !exists {
			chunk.Metadata[k] = v
		}
	}
}

// defaultChunk builds a chunk using the first capture group as Name and the
// trimmed line as Content.
func defaultChunk(path string, line int, sub []string) DocChunk {
	name := ""
	if len(sub) > 1 {
		name = sub[1]
	}
	return DocChunk{
		Source:    path,
		ChunkType: "",
		Name:      name,
		Content:   strings.TrimSpace(sub[0]),
		LineStart: line,
		LineEnd:   line,
		Metadata:  make(map[string]string),
	}
}
