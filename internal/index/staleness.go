// Package index provides code indexing, search, and staleness detection.
package index

import (
	"context"
	"fmt"
	"strings"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/types"
)

// LLMCaller defines the interface for making LLM chat calls.
// Staleness analysis uses this to verify doc-code consistency.
type LLMCaller interface {
	Chat(ctx context.Context, messages []types.Message) (string, error)
}

// StalenessReport holds the results of a staleness analysis.
type StalenessReport struct {
	DeadEdges           []*graph.Edge              `json:"dead_edges"`
	MissingTests        []*graph.Node              `json:"missing_tests"`
	SignatureMismatches []*graph.SignatureMismatch `json:"signature_mismatches"`
	DocInconsistencies  []DocInconsistency         `json:"doc_inconsistencies"`
	Summary             string                     `json:"summary"`
}

// DocInconsistency represents a documentation entry that doesn't match current code.
type DocInconsistency struct {
	DocPath       string `json:"doc_path"`
	CodeReference string `json:"code_reference"`
	Explanation   string `json:"explanation"`
}

// StalenessAnalyzer detects stale code references, missing tests, and doc inconsistencies.
type StalenessAnalyzer struct {
	searcher    Searcher
	isTestFile  func(string) bool
	maxFileSize int
}

// CreateStalenessAnalyzer creates a StalenessAnalyzer backed by the given Searcher.
func CreateStalenessAnalyzer(searcher Searcher, isTestFile func(string) bool, maxFileSize int) *StalenessAnalyzer {
	return &StalenessAnalyzer{
		searcher:    searcher,
		isTestFile:  isTestFile,
		maxFileSize: maxFileSize,
	}
}

// Analyze runs all staleness checks and returns a report.
func (a *StalenessAnalyzer) Analyze(ctx context.Context) (*StalenessReport, error) {
	gq := a.searcher.GraphQuery()

	deadEdges, err := gq.FindDeadEdges()
	if err != nil {
		return nil, fmt.Errorf("find dead edges: %w", err)
	}

	missingTests, err := gq.FindNodesWithoutTests(a.isTestFile)
	if err != nil {
		return nil, fmt.Errorf("find nodes without tests: %w", err)
	}

	mismatches, err := gq.FindSignatureMismatches(a.maxFileSize)
	if err != nil {
		return nil, fmt.Errorf("find signature mismatches: %w", err)
	}

	report := &StalenessReport{
		DeadEdges:           deadEdges,
		MissingTests:        missingTests,
		SignatureMismatches: mismatches,
	}

	report.Summary = a.BuildSummary(report)
	return report, nil
}

// CheckDocConsistency uses LLM to verify documentation matches current code.
func (a *StalenessAnalyzer) CheckDocConsistency(ctx context.Context, caller LLMCaller) ([]DocInconsistency, error) {
	results, err := a.searcher.Search(ctx, "documentation", 20)
	if err != nil {
		return nil, fmt.Errorf("search for docs: %w", err)
	}

	var docResults []Result
	for _, r := range results {
		if r.ChunkType == "doc" || strings.HasSuffix(r.FilePath, ".md") {
			docResults = append(docResults, r)
		}
	}

	if len(docResults) == 0 {
		return nil, nil
	}

	gq := a.searcher.GraphQuery()
	var inconsistencies []DocInconsistency

	for _, doc := range docResults {
		nodes, err := gq.SearchNodes(doc.ChunkName)
		if err != nil || len(nodes) == 0 {
			continue
		}

		node := nodes[0]
		codeRef := fmt.Sprintf("%s:%d-%d", node.FilePath, node.StartLine, node.EndLine)
		prompt := fmt.Sprintf(`You are a code documentation validator. Compare the documentation to the current code.

Documentation:
%s

Current Code:
%s (function %s)

Does the documentation accurately describe the current code? Answer:
- "CONSISTENT" if the doc matches the code
- "INCONSISTENT: <reason>" if the doc is outdated or wrong`, doc.Snippet, codeRef, node.Name)

		response, err := caller.Chat(ctx, []types.Message{
			{Role: "user", Content: prompt},
		})
		if err != nil {
			continue
		}

		if strings.HasPrefix(strings.TrimSpace(response), "INCONSISTENT") {
			inconsistencies = append(inconsistencies, DocInconsistency{
				DocPath:       doc.FilePath,
				CodeReference: codeRef,
				Explanation:   strings.TrimSpace(response),
			})
		}
	}

	return inconsistencies, nil
}

// BuildSummary returns a human-readable summary of the staleness report.
func (a *StalenessAnalyzer) BuildSummary(report *StalenessReport) string {
	var parts []string

	if n := len(report.DeadEdges); n > 0 {
		parts = append(parts, fmt.Sprintf("%d dead references", n))
	}
	if n := len(report.MissingTests); n > 0 {
		parts = append(parts, fmt.Sprintf("%d functions without tests", n))
	}
	if n := len(report.SignatureMismatches); n > 0 {
		parts = append(parts, fmt.Sprintf("%d signature mismatches", n))
	}
	if n := len(report.DocInconsistencies); n > 0 {
		parts = append(parts, fmt.Sprintf("%d doc inconsistencies", n))
	}

	if len(parts) == 0 {
		return "No staleness issues found."
	}
	return fmt.Sprintf("Found: %s.", strings.Join(parts, ", "))
}
