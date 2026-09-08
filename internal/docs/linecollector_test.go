package docs

import (
	"regexp"
	"testing"
)

func TestLineCollector_FirstRuleWins(t *testing.T) {
	c := NewLineCollector("test", []string{".x"}, nil,
		LineRule{
			Name:      "first",
			Match:     regexp.MustCompile(`^(\w+)`),
			ChunkType: "first_type",
			Meta:      map[string]string{"rule": "first"},
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				return DocChunk{Name: sub[1], Metadata: map[string]string{"from": "build"}}, true
			},
		},
		LineRule{
			Name:      "second",
			Match:     regexp.MustCompile(`^(\w+)`),
			ChunkType: "second_type",
		},
	)

	chunks, err := c.Collect("file.x", []byte("hello\nworld\n"))
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	// First rule wins -> chunk type from first rule, meta merged.
	if chunks[0].ChunkType != "first_type" {
		t.Errorf("chunks[0].ChunkType = %q, want first_type", chunks[0].ChunkType)
	}
	if chunks[0].Metadata["rule"] != "first" {
		t.Errorf("chunks[0].Metadata[rule] = %q, want first", chunks[0].Metadata["rule"])
	}
	if chunks[0].Metadata["from"] != "build" {
		t.Errorf("chunks[0].Metadata[from] = %q, want build", chunks[0].Metadata["from"])
	}
}

func TestLineCollector_Skip(t *testing.T) {
	skip := func(line string) bool { return line == "skip" }
	c := NewLineCollector("test", []string{".x"}, skip,
		LineRule{Name: "m", Match: regexp.MustCompile(`^(\w+)`), ChunkType: "t"},
	)

	chunks, err := c.Collect("file.x", []byte("skip\nkeep\n"))
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks, want 1", len(chunks))
	}
	if chunks[0].Name != "keep" {
		t.Errorf("Name = %q, want keep", chunks[0].Name)
	}
}

func TestLineCollector_BuildSkipReturnsFalse(t *testing.T) {
	c := NewLineCollector("test", []string{".x"}, nil,
		LineRule{
			Name:      "drop",
			Match:     regexp.MustCompile(`^(\w+)`),
			ChunkType: "t",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				if sub[1] == "no" {
					return DocChunk{}, false
				}
				return DocChunk{Name: sub[1]}, true
			},
		},
	)

	chunks, err := c.Collect("file.x", []byte("yes\nno\n"))
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks, want 1", len(chunks))
	}
	if chunks[0].Name != "yes" {
		t.Errorf("Name = %q, want yes", chunks[0].Name)
	}
}

func TestLineCollector_DefaultChunk(t *testing.T) {
	c := NewLineCollector("test", []string{".x"}, nil,
		LineRule{Name: "d", Match: regexp.MustCompile(`^([a-z]+) (\d+)$`), ChunkType: "doc_config"},
	)

	chunks, err := c.Collect("file.x", []byte("abc 123\n"))
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks, want 1", len(chunks))
	}
	if chunks[0].Name != "abc" {
		t.Errorf("Name = %q, want abc", chunks[0].Name)
	}
	if chunks[0].Content != "abc 123" {
		t.Errorf("Content = %q, want %q", chunks[0].Content, "abc 123")
	}
}
