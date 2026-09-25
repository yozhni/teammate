package tokenize

import "testing"

func TestHeuristic_Count(t *testing.T) {
	cases := []struct {
		name string
		text string
		want int
	}{
		{"empty", "", 0},
		{"single-word", "hello", 2},
		{"two-words", "hello world", 5},            // 2 + 1 (space) + 2
		{"code-line", "func main() {}", 6},         // 1 + 1 + 1 + 1 + 1 + 1
		{"unicode-word", "héllo", 2},               // letters, non-ASCII
		{"newlines", "a\nb", 3},                    // 1 + 1 + 1
		{"identifiers", "getUserByID", 3},          // 12 chars -> (12+3)/4 = 3
		{"operators", "a == b", 1 + 1 + 1 + 1 + 1}, // word, space, punct(==), space, word
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Heuristic{}).Count(tc.text); got != tc.want {
				t.Errorf("Count(%q) = %d, want %d", tc.text, got, tc.want)
			}
		})
	}
}

func TestHeuristic_CodeBeatsLenDiv4(t *testing.T) {
	// For symbol-heavy code, the heuristic should estimate more tokens than
	// the naive len/4 (BPE splits operators), i.e. it is not an under-count.
	code := "func main() { fmt.Println(greet(\"world\")) }"
	got := (Heuristic{}).Count(code)
	naive := len(code) / 4
	if got <= naive {
		t.Errorf("Count(code) = %d, want > len/4 (%d) for symbol-heavy code", got, naive)
	}
}

func TestDefaultTokenizer(t *testing.T) {
	if Default == nil {
		t.Fatal("Default tokenizer is nil")
	}
	if Default.Count("hello") == 0 {
		t.Error("Default.Count returned 0 for non-empty text")
	}
}
