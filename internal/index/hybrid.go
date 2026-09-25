package index

import (
	"context"
	"sort"
	"strings"
)

// HybridSearcher combines vector similarity and BM25 full-text search using reciprocal rank fusion.
type HybridSearcher struct {
	vectorQuerier VectorQuerier
	bm25Querier   BM25Querier
	rrfK          int
	codeWeight    float64
	minSimilarity float64
}

// CreateHybridSearcher builds a HybridSearcher with the given stores and ranking parameters.
func CreateHybridSearcher(vectorQuerier VectorQuerier, bm25Querier BM25Querier, rrfK int, codeWeight float64, minSimilarity float64) *HybridSearcher {
	return &HybridSearcher{
		vectorQuerier: vectorQuerier,
		bm25Querier:   bm25Querier,
		rrfK:          rrfK,
		codeWeight:    codeWeight,
		minSimilarity: minSimilarity,
	}
}

// Search executes a hybrid search across vector and BM25 indexes, returning the topK merged results.
func (h *HybridSearcher) Search(ctx context.Context, query string, embedding []float32, topK int) ([]Result, error) {
	count := h.vectorQuerier.Count()
	if count == 0 {
		return nil, nil // empty index: nothing to search
	}

	vectorResults, err := h.vectorQuerier.Query(ctx, embedding, count)
	if err != nil {
		return nil, err
	}

	// Filter out vector results below minimum similarity threshold
	if h.minSimilarity > 0 {
		filtered := make([]Result, 0, len(vectorResults))
		for _, r := range vectorResults {
			if r.Score >= h.minSimilarity {
				filtered = append(filtered, r)
			}
		}
		vectorResults = filtered
	}

	bm25Results, err := h.bm25Querier.Query(ctx, query, count)
	if err != nil {
		return nil, err
	}

	merged := h.rrfMerge(vectorResults, bm25Results, query, topK)
	return merged, nil
}

func (h *HybridSearcher) rrfMerge(vectorResults, bm25Results []Result, query string, topK int) []Result {
	scores := make(map[string]float64)
	results := make(map[string]Result)

	queryTerms := strings.Fields(strings.ToLower(query))

	h.scoreVectorResults(vectorResults, scores, results)
	h.scoreBM25Results(bm25Results, queryTerms, scores, results)

	merged := h.buildSortedResults(scores, results)

	if len(merged) > topK {
		merged = merged[:topK]
	}

	return merged
}

func (h *HybridSearcher) scoreVectorResults(vectorResults []Result, scores map[string]float64, results map[string]Result) {
	for rank, r := range vectorResults {
		score := 1.0 / float64(h.rrfK+rank+1)
		if r.ChunkType == "code" {
			score *= h.codeWeight
		}
		scores[r.ID] += score
		results[r.ID] = r
	}
}

func (h *HybridSearcher) scoreBM25Results(bm25Results []Result, queryTerms []string, scores map[string]float64, results map[string]Result) {
	for rank, r := range bm25Results {
		score := 1.0 / float64(h.rrfK+rank+1)

		nameLower := strings.ToLower(r.ChunkName)
		for _, term := range queryTerms {
			if len(term) > 2 && strings.Contains(nameLower, term) {
				break
			}
		}

		if r.ChunkType == "code" {
			score *= h.codeWeight
		}

		scores[r.ID] += score
		if existing, ok := results[r.ID]; ok {
			existing.Score = scores[r.ID]
			results[r.ID] = existing
		} else {
			r.Score = scores[r.ID]
			results[r.ID] = r
		}
	}
}

func (h *HybridSearcher) buildSortedResults(scores map[string]float64, results map[string]Result) []Result {
	merged := make([]Result, 0, len(scores))
	ids := make([]string, 0, len(scores))
	for id := range scores {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		r := results[id]
		r.Score = scores[id]
		merged = append(merged, r)
	}

	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Score != merged[j].Score {
			return merged[i].Score > merged[j].Score
		}
		return merged[i].ID < merged[j].ID
	})

	return merged
}
