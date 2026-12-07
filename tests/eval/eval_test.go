package eval

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/tests/testhelper"
)

var (
	codeIndexerOnce sync.Once
	codeIndexer     *index.Indexer
	codeIndexerErr  error

	docIndexerOnce sync.Once
	docIndexer     *index.Indexer
	docIndexerErr  error
)

func getCodeIndexer(t *testing.T) *index.Indexer {
	t.Helper()
	codeIndexerOnce.Do(func() {
		projectDir := testhelper.EnsureRepo(t, "cobra", "https://github.com/spf13/cobra.git")

		cfg := config.DefaultConfig()
		cfg.Indexing.IndexPath = filepath.Join(t.TempDir(), "index")
		cfg.Indexing.BackupPath = filepath.Join(t.TempDir(), "backups")
		cfg.Indexing.CollectDocs = false

		codeIndexer, codeIndexerErr = index.CreateIndexer(cfg)
		if codeIndexerErr != nil {
			return
		}
		_, codeIndexerErr = codeIndexer.IndexProject(context.Background(), projectDir)
	})
	if codeIndexerErr != nil {
		t.Fatalf("getCodeIndexer: %v", codeIndexerErr)
	}
	return codeIndexer
}

func getDocIndexer(t *testing.T) *index.Indexer {
	t.Helper()
	docIndexerOnce.Do(func() {
		projectDir := testhelper.EnsureRepo(t, "cobra", "https://github.com/spf13/cobra.git")

		cfg := config.DefaultConfig()
		cfg.Indexing.IndexPath = filepath.Join(t.TempDir(), "index")
		cfg.Indexing.BackupPath = filepath.Join(t.TempDir(), "backups")
		cfg.Indexing.CollectDocs = true

		docIndexer, docIndexerErr = index.CreateIndexer(cfg)
		if docIndexerErr != nil {
			return
		}
		_, docIndexerErr = docIndexer.IndexProject(context.Background(), projectDir)
	})
	if docIndexerErr != nil {
		t.Fatalf("getDocIndexer: %v", docIndexerErr)
	}
	return docIndexer
}

type EvalQuery struct {
	Query            string
	Type             string
	ExpectedFiles    []string
	ExpectedKeywords []string
	MinResults       int
	MaxRank          int
	ExpectedTop      string // assert top-1 result's file contains this
	Negative         bool   // assert query returns few/no results
}

var evalCodeQueries = []EvalQuery{
	// Category A: Search (code)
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
		Query:            "Where is error handling defined?",
		Type:             "navigation",
		ExpectedFiles:    []string{"command.go"},
		ExpectedKeywords: []string{"error"},
		MinResults:       3,
		MaxRank:          5,
	},
	// Category B: Planning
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
		ExpectedFiles:    []string{"completions.go", "yaml_docs.go", "md_docs.go"},
		ExpectedKeywords: []string{"output"},
		MinResults:       3,
		MaxRank:          5,
	},
	{
		Query:            "Plan adding persistent flags to all subcommands",
		Type:             "planning",
		ExpectedFiles:    []string{"command.go"},
		ExpectedKeywords: []string{"flag", "persistent"},
		MinResults:       3,
		MaxRank:          5,
	},
	{
		Query:            "How to add custom help template support?",
		Type:             "planning",
		ExpectedFiles:    []string{"command.go"},
		ExpectedKeywords: []string{"help", "template"},
		MinResults:       3,
		MaxRank:          5,
	},
	// Category C: Improvement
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
	{
		Query:            "How could the command aliases feature be improved?",
		Type:             "improvement",
		ExpectedFiles:    []string{"command.go"},
		ExpectedKeywords: []string{"alias"},
		MinResults:       3,
		MaxRank:          5,
	},
	// Category E: Ranking precision (top-1)
	{
		Query:         "Execute() entry point",
		Type:          "navigation",
		ExpectedTop:   "command.go",
		MinResults:    1,
		MaxRank:       5,
		ExpectedFiles: []string{"command.go"},
	},
	{
		Query:         "flag.FlagSet usage",
		Type:          "navigation",
		ExpectedTop:   "command.go",
		MinResults:    1,
		MaxRank:       5,
		ExpectedFiles: []string{"command.go"},
	},
	// Category F: Negative (no relevant results)
	{
		Query:    "quantum entanglement",
		Type:     "negative",
		Negative: true,
	},
	{
		Query:    "recipe for borscht",
		Type:     "negative",
		Negative: true,
	},
	// Category G: Cross-file refs
	{
		Query:            "pflag dependency usage",
		Type:             "navigation",
		ExpectedFiles:    []string{"go.mod", "command.go", "flag_groups.go"},
		ExpectedKeywords: []string{"pflag"},
		MinResults:       2,
		MaxRank:          5,
	},
	{
		Query:            "markdown doc generation helpers",
		Type:             "navigation",
		ExpectedFiles:    []string{"md_docs.go"},
		ExpectedKeywords: []string{"markdown"},
		MinResults:       2,
		MaxRank:          5,
	},
	// Category H: Synonyms (stable top-3 across phrasings)
	{
		Query:         "run a command",
		Type:          "navigation",
		ExpectedTop:   "command.go",
		MinResults:    1,
		MaxRank:       5,
		ExpectedFiles: []string{"command.go"},
	},
	{
		Query:         "how do commands run",
		Type:          "navigation",
		ExpectedTop:   "command.go",
		MinResults:    1,
		MaxRank:       5,
		ExpectedFiles: []string{"command.go"},
	},
}

var evalDocQueries = []EvalQuery{
	// Category D: Doc-focused (for WithDocs test)
	{
		Query:            "What is cobra?",
		Type:             "doc",
		ExpectedFiles:    []string{"README.md"},
		ExpectedKeywords: []string{"cobra", "command"},
		MinResults:       2,
		MaxRank:          5,
	},
	{
		Query:            "How to install cobra?",
		Type:             "doc",
		ExpectedFiles:    []string{"README.md"},
		ExpectedKeywords: []string{"install"},
		MinResults:       2,
		MaxRank:          5,
	},
	{
		Query:            "Cobra command examples",
		Type:             "doc",
		ExpectedFiles:    []string{"README.md"},
		ExpectedKeywords: []string{"example", "command"},
		MinResults:       2,
		MaxRank:          5,
	},
	{
		Query:            "cobra license",
		Type:             "doc",
		ExpectedFiles:    []string{"LICENSE"},
		ExpectedKeywords: []string{"license"},
		MinResults:       1,
		MaxRank:          5,
	},
	{
		Query:            "cobra active help",
		Type:             "doc",
		ExpectedFiles:    []string{"active_help.md"},
		ExpectedKeywords: []string{"active", "help"},
		MinResults:       1,
		MaxRank:          5,
	},
	{
		Query:            "cobra completions documentation",
		Type:             "doc",
		ExpectedFiles:    []string{"user_guide.md"},
		ExpectedKeywords: []string{"completion"},
		MinResults:       1,
		MaxRank:          5,
	},
	{
		Query:            "cobra contributing guidelines",
		Type:             "doc",
		ExpectedFiles:    []string{"CONTRIBUTING.md"},
		ExpectedKeywords: []string{"contributing"},
		MinResults:       1,
		MaxRank:          5,
	},
}

func TestEvalQueries(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	for _, q := range evalCodeQueries {
		if q.Negative {
			continue
		}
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

	idx := getDocIndexer(t)

	docCountTotal := 0
	for _, q := range evalDocQueries {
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

			if codeCount == 0 && q.Type != "doc" {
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

func TestEvalQueryPrecision(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	for _, q := range evalCodeQueries {
		if q.ExpectedTop == "" || q.Negative {
			continue
		}
		t.Run(q.Query, func(t *testing.T) {
			results, err := idx.Search(context.Background(), q.Query, 5)
			if err != nil {
				t.Fatalf("Search() error: %v", err)
			}
			evalResults(t, results, q)
		})
	}
}

func TestEvalNegativeQueries(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	for _, q := range evalCodeQueries {
		if !q.Negative {
			continue
		}
		t.Run(q.Query, func(t *testing.T) {
			results, err := idx.Search(context.Background(), q.Query, 5)
			if err != nil {
				t.Fatalf("Search() error: %v", err)
			}
			if len(results) > 1 {
				t.Errorf("negative query %q returned %d results, want 0 or 1", q.Query, len(results))
			}
		})
	}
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

	if q.MaxRank > 0 && len(results) > q.MaxRank {
		t.Errorf("got %d results, want at most %d (MaxRank)", len(results), q.MaxRank)
	}

	if q.ExpectedTop != "" {
		if len(results) == 0 {
			t.Error("no results to check ExpectedTop")
		} else if !strings.Contains(results[0].FilePath, q.ExpectedTop) {
			t.Errorf("top-1 result file %q does not contain %q", results[0].FilePath, q.ExpectedTop)
		}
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

func TestEvalSearchConsistency(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	queries := []string{
		"command execution",
		"error handling",
		"completion generation",
	}

	for _, q := range queries {
		t.Run(q, func(t *testing.T) {
			results5, err := idx.Search(context.Background(), q, 5)
			if err != nil {
				t.Fatalf("Search(5) error: %v", err)
			}
			results10, err := idx.Search(context.Background(), q, 10)
			if err != nil {
				t.Fatalf("Search(10) error: %v", err)
			}

			if len(results5) == 0 {
				t.Error("Search(5) returned no results")
			}
			if len(results10) == 0 {
				t.Error("Search(10) returned no results")
			}

			for i := 0; i < len(results5) && i < len(results10); i++ {
				if results5[i].FilePath != results10[i].FilePath {
					t.Errorf("top-%d result %d: got %s, want %s", 5, i, results5[i].FilePath, results10[i].FilePath)
				}
			}
		})
	}
}

func TestEvalSearchDeterminism(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	query := "command execution"
	var prevResults []index.Result
	for i := 0; i < 5; i++ {
		results, err := idx.Search(context.Background(), query, 5)
		if err != nil {
			t.Fatalf("Search iteration %d error: %v", i, err)
		}
		if prevResults != nil {
			if len(results) != len(prevResults) {
				t.Errorf("iteration %d: result count %d != %d", i, len(results), len(prevResults))
			}
			for j := 0; j < len(results) && j < len(prevResults); j++ {
				if results[j].FilePath != prevResults[j].FilePath {
					t.Errorf("iteration %d, position %d: got %s, want %s", i, j, results[j].FilePath, prevResults[j].FilePath)
				}
			}
		}
		prevResults = results
		time.Sleep(10 * time.Millisecond)
	}
}

func TestEvalGraphQuery_Callers(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	gq := idx.GraphQuery()
	nodes, err := gq.SearchNodes("Execute")
	if err != nil {
		t.Fatalf("SearchNodes(Execute) error: %v", err)
	}
	if len(nodes) == 0 {
		t.Fatal("no Execute node found")
	}

	for _, node := range nodes {
		callers, err := gq.FindCallers(node.ID)
		if err != nil {
			t.Errorf("FindCallers(%s) error: %v", node.Name, err)
			continue
		}
		t.Logf("FindCallers(%s): %d callers", node.Name, len(callers))
		for _, c := range callers {
			t.Logf("  caller: %s (file=%s)", c.Caller.Name, c.Edge.FilePath)
		}
	}
}

func TestEvalGraphQuery_Callees(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	gq := idx.GraphQuery()
	nodes, err := gq.SearchNodes("Execute")
	if err != nil {
		t.Fatalf("SearchNodes(Execute) error: %v", err)
	}
	if len(nodes) == 0 {
		t.Fatal("no Execute node found")
	}

	for _, node := range nodes {
		callees, err := gq.FindCallees(node.ID)
		if err != nil {
			t.Errorf("FindCallees(%s) error: %v", node.Name, err)
			continue
		}
		t.Logf("FindCallees(%s): %d callees", node.Name, len(callees))
		for _, c := range callees {
			t.Logf("  callee: %s (file=%s)", c.Callee.Name, c.Edge.FilePath)
		}
	}
}

func TestEvalGraphQuery_Dependencies(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	gq := idx.GraphQuery()
	deps, err := gq.FindPackageDependencies("github.com/spf13/cobra")
	if err != nil {
		t.Fatalf("FindPackageDependencies error: %v", err)
	}
	t.Logf("Package dependencies: %d", len(deps))
	for _, d := range deps {
		t.Logf("  dep: %s (external=%v)", d.Package.Name, d.IsExternal)
	}

}

func TestEvalGraphQuery_NodeContext(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	gq := idx.GraphQuery()
	nodes, err := gq.SearchNodes("Execute")
	if err != nil {
		t.Fatalf("SearchNodes(Execute) error: %v", err)
	}
	if len(nodes) == 0 {
		t.Fatal("no Execute node found")
	}

	// SearchNodes is a case-insensitive substring search, so it also returns
	// execute and ExecuteC. This test is about the exact Execute method, not
	// whichever match the store happened to return first.
	var nodeID int64
	for _, n := range nodes {
		if n.Name == "Execute" {
			nodeID = n.ID
			break
		}
	}
	if nodeID == 0 {
		t.Fatalf("no exact Execute node among %d matches", len(nodes))
	}

	ctx, err := gq.GetNodeContext(nodeID)
	if err != nil {
		t.Fatalf("GetNodeContext(Execute) error: %v", err)
	}

	t.Logf("NodeContext for %s:", ctx.Node.Name)
	t.Logf("  Callers: %d", len(ctx.Callers))
	t.Logf("  Callees: %d", len(ctx.Callees))

	if ctx.Node.Name != "Execute" {
		t.Errorf("expected the exact Execute node, got %s", ctx.Node.Name)
	}
}

func TestEvalGraphQuery_Stats(t *testing.T) {
	if !testhelper.OllamaRunning() {
		t.Skip("WARNING: Ollama not running, skipping eval test")
	}

	idx := getCodeIndexer(t)

	gq := idx.GraphQuery()
	stats, err := gq.GetStats()
	if err != nil {
		t.Fatalf("GetStats() error: %v", err)
	}

	t.Logf("Graph stats: %d nodes, %d edges", stats.NodeCount, stats.EdgeCount)

	if stats.NodeCount == 0 {
		t.Error("expected at least one node")
	}
	if stats.EdgeCount == 0 {
		t.Error("expected at least one edge")
	}
}
