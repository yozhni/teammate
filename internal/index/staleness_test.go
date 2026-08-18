package index

import (
	"context"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/types"
)

type stubSearcher struct {
	results []Result
	query   *graph.Query
}

func (s *stubSearcher) Search(_ context.Context, _ string, _ int) ([]Result, error) {
	return s.results, nil
}

func (s *stubSearcher) GraphQuery() *graph.Query {
	return s.query
}

type stubLLMCaller struct {
	response string
	err      error
}

func (c *stubLLMCaller) Chat(_ context.Context, _ []types.Message) (string, error) {
	return c.response, c.err
}

func createStubSearcher(t *testing.T, results []Result) *stubSearcher {
	t.Helper()
	store, err := graph.CreateStore(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})
	return &stubSearcher{results: results, query: graph.CreateQuery(store)}
}

func TestStalenessAnalyzer_Analyze_Clean(t *testing.T) {
	searcher := createStubSearcher(t, nil)
	analyzer := CreateStalenessAnalyzer(searcher, func(string) bool { return false }, 50*1024*1024)

	report, err := analyzer.Analyze(context.Background())
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if len(report.DeadEdges) != 0 {
		t.Errorf("expected 0 dead edges, got %d", len(report.DeadEdges))
	}
	if len(report.MissingTests) != 0 {
		t.Errorf("expected 0 missing tests, got %d", len(report.MissingTests))
	}
	if len(report.SignatureMismatches) != 0 {
		t.Errorf("expected 0 signature mismatches, got %d", len(report.SignatureMismatches))
	}
	if report.Summary != "No staleness issues found." {
		t.Errorf("unexpected summary: %s", report.Summary)
	}
}

func TestStalenessAnalyzer_Analyze_DeadEdges(t *testing.T) {
	store, err := graph.CreateStore(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	nodeA, err := store.UpsertNode(&graph.Node{Name: "A", Kind: graph.NodeFunction, FilePath: "a.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Edge referencing non-existent target
	_, err = store.UpsertEdge(&graph.Edge{SourceID: nodeA, TargetID: 99999, Kind: graph.EdgeCalls, FilePath: "a.go", LineNumber: 5})
	if err != nil {
		t.Fatal(err)
	}

	searcher := &stubSearcher{results: nil, query: graph.CreateQuery(store)}
	analyzer := CreateStalenessAnalyzer(searcher, func(string) bool { return false }, 50*1024*1024)

	report, err := analyzer.Analyze(context.Background())
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if len(report.DeadEdges) != 1 {
		t.Fatalf("expected 1 dead edge, got %d", len(report.DeadEdges))
	}
}

func TestStalenessAnalyzer_Analyze_MissingTests(t *testing.T) {
	store, err := graph.CreateStore(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	_, err = store.UpsertNode(&graph.Node{Name: "Login", Kind: graph.NodeFunction, FilePath: "auth.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	searcher := &stubSearcher{results: nil, query: graph.CreateQuery(store)}
	analyzer := CreateStalenessAnalyzer(searcher, func(string) bool { return false }, 50*1024*1024)

	report, err := analyzer.Analyze(context.Background())
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if len(report.MissingTests) != 1 {
		t.Fatalf("expected 1 missing test, got %d", len(report.MissingTests))
	}
	if report.MissingTests[0].Name != "Login" {
		t.Errorf("expected Login, got %s", report.MissingTests[0].Name)
	}
}

func TestStalenessAnalyzer_CheckDocConsistency_Consistent(t *testing.T) {
	store, err := graph.CreateStore(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	nodeID, err := store.UpsertNode(&graph.Node{Name: "Login", Kind: graph.NodeFunction, FilePath: "auth.go", StartLine: 10, EndLine: 20})
	if err != nil {
		t.Fatal(err)
	}
	_ = nodeID

	docResults := []Result{
		{FilePath: "docs/auth.md", ChunkType: "doc", ChunkName: "Login", Snippet: "Login authenticates users"},
	}
	searcher := &stubSearcher{results: docResults, query: graph.CreateQuery(store)}
	analyzer := CreateStalenessAnalyzer(searcher, func(string) bool { return false }, 50*1024*1024)

	caller := &stubLLMCaller{response: "CONSISTENT"}
	inconsistencies, err := analyzer.CheckDocConsistency(context.Background(), caller)
	if err != nil {
		t.Fatalf("CheckDocConsistency failed: %v", err)
	}

	if len(inconsistencies) != 0 {
		t.Errorf("expected 0 inconsistencies, got %d", len(inconsistencies))
	}
}

func TestStalenessAnalyzer_CheckDocConsistency_Inconsistent(t *testing.T) {
	store, err := graph.CreateStore(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	nodeID, err := store.UpsertNode(&graph.Node{Name: "Login", Kind: graph.NodeFunction, FilePath: "auth.go", StartLine: 10, EndLine: 20})
	if err != nil {
		t.Fatal(err)
	}
	_ = nodeID

	docResults := []Result{
		{FilePath: "docs/auth.md", ChunkType: "doc", ChunkName: "Login", Snippet: "Login returns a bool"},
	}
	searcher := &stubSearcher{results: docResults, query: graph.CreateQuery(store)}
	analyzer := CreateStalenessAnalyzer(searcher, func(string) bool { return false }, 50*1024*1024)

	caller := &stubLLMCaller{response: "INCONSISTENT: doc says returns bool but code returns error"}
	inconsistencies, err := analyzer.CheckDocConsistency(context.Background(), caller)
	if err != nil {
		t.Fatalf("CheckDocConsistency failed: %v", err)
	}

	if len(inconsistencies) != 1 {
		t.Fatalf("expected 1 inconsistency, got %d", len(inconsistencies))
	}
	if inconsistencies[0].DocPath != "docs/auth.md" {
		t.Errorf("expected docs/auth.md, got %s", inconsistencies[0].DocPath)
	}
}
