package cli

import (
	"testing"
	"time"

	"github.com/yozhni/teammate/tests/testhelper"
)

// cliBudget is the wall-clock budget for a single `teammate search` invocation
// once the model and index are warm and the machine is not under load.
const cliBudget = 5 * time.Second

// searchSamples is the number of `teammate search` runs per query; the fastest
// is asserted. A deterministic regression (an added sleep, an extra Ollama
// round-trip) inflates every sample and survives the minimum, whereas transient
// contention from the other Ollama-backed packages running in parallel only
// inflates some samples.
const searchSamples = 5

// fastestSearch runs `teammate search` with args the given number of times and
// returns the shortest wall-clock duration. It fails the test on the first run
// that returns an error.
func fastestSearch(t *testing.T, dir string, args ...string) time.Duration {
	t.Helper()

	fastest := time.Duration(1<<63 - 1)
	full := append(append([]string{}, args...), dir)

	for i := 0; i < searchSamples; i++ {
		start := time.Now()
		_, stderr, err := testhelper.RunCommand(t, binary, full...)
		elapsed := time.Since(start)

		if err != nil {
			t.Fatalf("search %v failed: %v\n%s", args, err, stderr)
		}

		if elapsed < fastest {
			fastest = elapsed
		}
	}

	return fastest
}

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

	// Warm-up run: pay the embedding model load so measured runs are warm.
	fastestSearch(t, dir, "search", "warmup")

	queries := []string{
		"login function",
		"validate token",
		"handle request",
		"authentication",
	}

	var totalSearchTime time.Duration
	var maxSearchTime time.Duration

	for _, q := range queries {
		fastest := fastestSearch(t, dir, "search", q)
		t.Logf("Query %q: %s (fastest of %d)", q, fastest, searchSamples)

		totalSearchTime += fastest
		if fastest > maxSearchTime {
			maxSearchTime = fastest
		}

		if fastest > cliBudget {
			t.Errorf("query %q took %s, budget %s", q, fastest, cliBudget)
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

	// Warm-up run: pay the embedding model load so measured runs are warm.
	fastestSearch(t, dir, "search", "warmup")

	// Test with different top-k values
	topKValues := []string{"1", "5", "10"}

	for _, topK := range topKValues {
		fastest := fastestSearch(t, dir, "search", "--top-k", topK, "function")
		t.Logf("top-k=%s: %s (fastest of %d)", topK, fastest, searchSamples)

		if fastest > cliBudget {
			t.Errorf("top-k=%s took %s, budget %s", topK, fastest, cliBudget)
		}
	}
}
