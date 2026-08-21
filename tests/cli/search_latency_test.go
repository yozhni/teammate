package cli

import (
	"testing"
	"time"

	"github.com/yozhni/teammate/tests/testhelper"
)

// TestSearchCommandLatency measures the end-to-end response time of `teammate search`.
func TestSearchCommandLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping search latency test")
	}

	dir := testhelper.SetupTestProject(t)

	// Index the project first
	indexStart := time.Now()
	_, stderr, err := testhelper.RunCommand(t, binary, "index", dir)
	if err != nil {
		t.Fatalf("index failed: %v\n%s", err, stderr)
	}
	indexTime := time.Since(indexStart)
	t.Logf("Index time: %s", indexTime)

	// Search budget: 5s for CLI (includes process startup + index load)
	const cliBudget = 5 * time.Second

	queries := []string{
		"login function",
		"validate token",
		"handle request",
		"authentication",
	}

	var totalSearchTime time.Duration
	var maxSearchTime time.Duration

	for _, q := range queries {
		searchStart := time.Now()
		_, stderr, err := testhelper.RunCommand(t, binary, "search", q, dir)
		searchTime := time.Since(searchStart)

		if err != nil {
			t.Errorf("search %q error: %v\n%s", q, err, stderr)
			continue
		}

		t.Logf("Query %q: %s", q, searchTime)

		totalSearchTime += searchTime
		if searchTime > maxSearchTime {
			maxSearchTime = searchTime
		}

		if searchTime > cliBudget {
			t.Errorf("query %q took %s, budget %s", q, searchTime, cliBudget)
		}
	}

	avgSearchTime := totalSearchTime / time.Duration(len(queries))
	t.Logf("CLI search stats: avg=%s max=%s budget=%s", avgSearchTime, maxSearchTime, cliBudget)
}

// TestSearchCommandWithTopKLatency measures search latency with custom top-k.
func TestSearchCommandWithTopKLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping search latency test")
	}

	dir := testhelper.SetupTestProject(t)

	// Index the project first
	_, stderr, err := testhelper.RunCommand(t, binary, "index", dir)
	if err != nil {
		t.Fatalf("index failed: %v\n%s", err, stderr)
	}

	const cliBudget = 5 * time.Second

	// Test with different top-k values
	topKValues := []string{"1", "5", "10"}

	for _, topK := range topKValues {
		searchStart := time.Now()
		_, stderr, err := testhelper.RunCommand(t, binary, "search", "--top-k", topK, "function", dir)
		searchTime := time.Since(searchStart)

		if err != nil {
			t.Errorf("search --top-k=%s error: %v\n%s", topK, err, stderr)
			continue
		}

		t.Logf("top-k=%s: %s", topK, searchTime)

		if searchTime > cliBudget {
			t.Errorf("top-k=%s took %s, budget %s", topK, searchTime, cliBudget)
		}
	}
}
