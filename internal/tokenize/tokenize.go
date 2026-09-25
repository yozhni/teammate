// Package tokenize estimates token counts for text, used for LLM context
// budgeting. It provides a code-aware heuristic behind a Tokenizer interface
// so a real BPE tokenizer can be swapped in later without touching callers.
package tokenize

import "unicode"

// Tokenizer counts the number of tokens in a text.
type Tokenizer interface {
	Count(text string) int
}

// Default is the tokenizer used when no other is supplied.
var Default Tokenizer = Heuristic{}

// Heuristic is a lightweight, dependency-free token estimator tuned for code
// and prose. It approximates BPE tokenization by summing per-run estimates:
//   - identifiers/words/numbers: ~4 characters per token
//   - punctuation/symbol runs:  ~2 characters per token (operators often split)
//   - whitespace runs:          ~8 characters per token (mostly free)
//
// It is intentionally a mild over-estimate for code, which keeps prompts safely
// inside the model's context window.
type Heuristic struct{}

// Count returns the estimated token count for text.
func (Heuristic) Count(text string) int {
	if text == "" {
		return 0
	}

	const (
		runNone = iota
		runWord
		runSpace
		runPunct
	)

	tokens := 0
	runLen := 0
	runKind := runNone

	flush := func() {
		switch runKind {
		case runWord:
			tokens += (runLen + 3) / 4
		case runSpace:
			tokens += (runLen + 7) / 8
		case runPunct:
			tokens += (runLen + 1) / 2
		}
		runLen = 0
		runKind = runNone
	}

	for _, r := range text {
		var kind int
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			kind = runWord
		case unicode.IsSpace(r):
			kind = runSpace
		default:
			kind = runPunct
		}
		if kind != runKind {
			flush()
			runKind = kind
		}
		runLen++
	}
	flush()

	return tokens
}
