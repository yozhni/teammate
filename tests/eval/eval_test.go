package eval

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/tests/testhelper"
)

type EvalQuery struct {
	Query            string
	Type             string
	ExpectedFiles    []string
	ExpectedKeywords []string
	MinResults       int
	MaxRank          int
}

var evalQueries = []EvalQuery{
	{
		Query:            "How are commands executed?",
		Type:             "navigation",
		ExpectedFiles:    []string{"command.go"},
		ExpectedKeywords: []string{"execute", "command"},
		MinResults:       3,
		MaxRank:          5,
	},
	{
		Query:            "Where is argument validation?",
		Type:             "navigation",
		ExpectedFiles:    []string{"args.go"},
		ExpectedKeywords: []string{"args"},
		MinResults:       3,
		MaxRank:          5,
	},
	{
		Query:            "Find all completion generators",
		Type:             "navigation",
		ExpectedFiles:    []string{"completions.go", "bash_completions.go"},
		ExpectedKeywords: []string{"completion"},
		MinResults:       3,
		MaxRank:          5,
	},
	{
		Query:            "How does flag handling work in cobra?",
		Type:             "navigation",
		ExpectedFiles:    []string{"command.go"},
		ExpectedKeywords: []string{"flag"},
		MinResults:       3,
		MaxRank:          5,
	},
	{
		Query:            "Write a plan to add a new subcommand to cobra",
		Type:             "planning",
		ExpectedFiles:    []string{"command.go"},
		ExpectedKeywords: []string{"command"},
		MinResults:       3,
		MaxRank:          5,
	},
	{
		Query:            "How would you add JSON output support to cobra?",
		Type:             "planning",
		ExpectedFiles:    []string{"command.go", "cobra.go"},
		ExpectedKeywords: []string{"output"},
		MinResults:       3,
		MaxRank:          5,
	},
	{
		Query:            "Offer improvements to the error handling in command execution",
		Type:             "improvement",
		ExpectedFiles:    []string{"command.go"},
		ExpectedKeywords: []string{"error"},
		MinResults:       3,
		MaxRank:          5,
	},
	{
		Query:            "Suggest improvements for shell completion generation",
		Type:             "improvement",
		ExpectedFiles:    []string{"completions.go", "bash_completions.go", "shell_completions.go"},
		ExpectedKeywords: []string{"completion"},
		MinResults:       3,
		MaxRank:          5,
	},
}

func TestEvalQueries(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	projectDir := testhelper.EnsureRepo(t, "cobra", "https://github.com/spf13/cobra.git")

	cfg := config.DefaultConfig()
	cfg.Indexing.IndexPath = filepath.Join(t.TempDir(), "index")
	cfg.Indexing.BackupPath = filepath.Join(t.TempDir(), "backups")
	cfg.Indexing.CollectDocs = false // Disable doc collection for code-focused eval

	idx, err := index.NewIndexer(cfg)
	if err != nil {
		t.Fatalf("NewIndexer() error: %v", err)
	}

	stats, err := idx.IndexProject(context.Background(), projectDir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}
	t.Logf("Indexed %d files, %d chunks in %v", stats.Files, stats.Chunks, stats.Duration)

	for _, q := range evalQueries {
		t.Run(q.Query, func(t *testing.T) {
			results, err := idx.Search(context.Background(), q.Query, 5)
			if err != nil {
				t.Fatalf("Search() error: %v", err)
			}

			if len(results) == 0 {
				t.Error("no results returned")
				return
			}

			if q.MinResults > 0 && len(results) < q.MinResults {
				t.Errorf("got %d results, want at least %d", len(results), q.MinResults)
			}

			evalResults(t, results, q)
		})
	}
}

func TestEvalQueries_WithDocs(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	projectDir := testhelper.EnsureRepo(t, "cobra", "https://github.com/spf13/cobra.git")

	cfg := config.DefaultConfig()
	cfg.Indexing.IndexPath = filepath.Join(t.TempDir(), "index")
	cfg.Indexing.BackupPath = filepath.Join(t.TempDir(), "backups")
	cfg.Indexing.CollectDocs = true

	idx, err := index.NewIndexer(cfg)
	if err != nil {
		t.Fatalf("NewIndexer() error: %v", err)
	}

	stats, err := idx.IndexProject(context.Background(), projectDir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}
	t.Logf("Indexed %d files, %d chunks in %v", stats.Files, stats.Chunks, stats.Duration)

	if stats.Chunks == 0 {
		t.Error("no chunks indexed")
	}

	docCountTotal := 0
	for _, q := range evalQueries {
		t.Run(q.Query, func(t *testing.T) {
			results, err := idx.Search(context.Background(), q.Query, 10)
			if err != nil {
				t.Fatalf("Search() error: %v", err)
			}

			if len(results) == 0 {
				t.Error("no results returned")
				return
			}

			docCount := 0
			codeCount := 0
			for _, r := range results {
				if strings.HasPrefix(r.ChunkType, "doc_") {
					docCount++
				} else {
					codeCount++
				}
			}
			docCountTotal += docCount

			t.Logf("Query: %s", q.Query)
			for i, r := range results {
				snippet := r.Snippet
				if len(snippet) > 80 {
					snippet = snippet[:80] + "..."
				}
				t.Logf("  %d. %s:%d-%d [%s] %s (score: %.4f) snippet=%q",
					i+1, filepath.Base(r.FilePath), r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName, r.Score, snippet)
			}

			if codeCount == 0 {
				t.Error("expected at least one code result alongside doc results")
			}

			for _, kw := range q.ExpectedKeywords {
				found := false
				for _, r := range results {
					if strings.Contains(strings.ToLower(r.ChunkName), strings.ToLower(kw)) ||
						strings.Contains(strings.ToLower(r.FilePath), strings.ToLower(kw)) ||
						strings.Contains(strings.ToLower(r.Snippet), strings.ToLower(kw)) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("keyword %q not found in any result", kw)
				}
			}
		})
	}

	if docCountTotal == 0 {
		t.Error("expected at least one doc chunk across all queries when CollectDocs=true")
	}
	t.Logf("total doc chunks found across all queries: %d", docCountTotal)
}

func evalResults(t *testing.T, results []index.Result, q EvalQuery) {
	t.Helper()

	t.Logf("Query: %s", q.Query)
	for i, r := range results {
		snippet := r.Snippet
		if len(snippet) > 80 {
			snippet = snippet[:80] + "..."
		}
		t.Logf("  %d. %s:%d-%d [%s] %s (score: %.4f) snippet=%q",
			i+1, filepath.Base(r.FilePath), r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName, r.Score, snippet)
	}

	if len(q.ExpectedFiles) > 0 {
		found := false
		for _, r := range results {
			for _, ef := range q.ExpectedFiles {
				if strings.Contains(r.FilePath, ef) {
					found = true
					break
				}
			}
		}
		if !found {
			t.Errorf("no results contain expected files %v", q.ExpectedFiles)
		}
	}

	if len(q.ExpectedKeywords) > 0 {
		for _, kw := range q.ExpectedKeywords {
			found := false
			for _, r := range results {
				if strings.Contains(strings.ToLower(r.ChunkName), strings.ToLower(kw)) ||
					strings.Contains(strings.ToLower(r.FilePath), strings.ToLower(kw)) ||
					strings.Contains(strings.ToLower(r.Snippet), strings.ToLower(kw)) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("keyword %q not found in any result", kw)
			}
		}
	}
}
