package conv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHistory_RoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), sessionsDir, "s1.json")

	h := &History{}
	h.Append("q1", "a1")
	h.Append("q2", "a2")
	if err := h.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Messages) != 4 {
		t.Fatalf("got %d messages, want 4", len(got.Messages))
	}
	if got.Messages[0].Role != "user" || got.Messages[0].Content != "q1" {
		t.Errorf("first message = %+v, want user/q1", got.Messages[0])
	}
	if got.Messages[3].Role != "assistant" || got.Messages[3].Content != "a2" {
		t.Errorf("last message = %+v, want assistant/a2", got.Messages[3])
	}
}

func TestHistory_LoadMissing(t *testing.T) {
	h, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if len(h.Messages) != 0 {
		t.Errorf("expected empty history, got %d messages", len(h.Messages))
	}
}

func TestHistory_LoadCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("expected error for corrupt session file")
	}
}

func TestHistory_Trim(t *testing.T) {
	h := &History{}
	for i := 0; i < 5; i++ {
		h.Append("q", "a")
	}
	h.Trim(2)
	if len(h.Messages) != 4 {
		t.Fatalf("got %d messages, want 4 (2 turns)", len(h.Messages))
	}

	// Non-positive max leaves history unchanged.
	h.Trim(0)
	if len(h.Messages) != 4 {
		t.Errorf("Trim(0) changed history to %d messages", len(h.Messages))
	}
}

func TestHistory_Clear(t *testing.T) {
	h := &History{}
	h.Append("q", "a")
	h.Clear()
	if len(h.Messages) != 0 {
		t.Errorf("Clear left %d messages", len(h.Messages))
	}
}

func TestSessionPath(t *testing.T) {
	path, err := SessionPath("/proj", "work")
	if err != nil {
		t.Fatalf("SessionPath: %v", err)
	}
	want := filepath.Join("/proj", sessionsDir, "work.json")
	if path != want {
		t.Errorf("path = %q, want %q", path, want)
	}

	for _, bad := range []string{"", "../evil", "a/b", `a\b`} {
		if _, err := SessionPath("/proj", bad); err == nil {
			t.Errorf("SessionPath(%q) expected error", bad)
		}
	}
}
