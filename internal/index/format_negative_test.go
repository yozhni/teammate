package index

import (
	"strings"
	"testing"
)

// A miss on the exact name must not render near-name candidates as possible
// answers. The fixtures are the E2E failing traces:
//   - cypress unknown-page: homeSaucePage2 returned LoginPage.js (homeSaucePage)
//   - aifinder unknown-symbol: parse_invoice_pdf returned generate_test_data.py
func TestFormatDefinitionResult_NoCandidatesOnTrueMiss(t *testing.T) {
	tests := []struct {
		name       string
		symbol     string
		candidates []Result
		forbidden  string
	}{
		{
			name:   "cypress unknown-page near name",
			symbol: "homeSaucePage2",
			candidates: []Result{
				{
					FilePath: "cypress/pages/LoginPage.js", LineStart: 1, LineEnd: 20,
					ChunkType: "type", ChunkName: "homeSaucePage", Score: 0.92,
					Snippet: "class homeSaucePage {",
				},
			},
			forbidden: "cypress/pages/LoginPage.js",
		},
		{
			name:   "aifinder unknown-symbol near name",
			symbol: "parse_invoice_pdf",
			candidates: []Result{
				{
					FilePath: "data/generate_test_data.py", LineStart: 10, LineEnd: 20,
					ChunkType: "function", ChunkName: "generate_test_data", Score: 0.81,
					Snippet: "def generate_test_data():",
				},
			},
			forbidden: "data/generate_test_data.py",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := FormatDefinitionResult(tt.symbol, nil, tt.candidates)
			if !strings.Contains(out, "NO EXACT DEFINITION") {
				t.Fatalf("expected the exact-definition miss header, got:\n%s", out)
			}
			if strings.Contains(out, tt.forbidden) {
				t.Errorf("true miss renders near-name candidate %q:\n%s", tt.forbidden, out)
			}
		})
	}
}
