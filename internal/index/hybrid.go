package index

import (
	"context"
	"sort"
	"strings"
)

type HybridSearcher struct {
	vectorStore VectorStore
	bm25Index   BM25Index
	rrfK        int
}

func NewHybridSearcher(vectorStore VectorStore, bm25Index BM25Index, rrfK int) *HybridSearcher {
	return &HybridSearcher{
		vectorStore: vectorStore,
		bm25Index:   bm25Index,
		rrfK:        rrfK,
	}
}

func (h *HybridSearcher) Search(ctx context.Context, query string, embedding []float32, topK int) ([]Result, error) {
	vectorResults, err := h.vectorStore.Query(ctx, embedding, topK)
	if err != nil {
		return nil, err
	}

	bm25Results, err := h.bm25Index.Query(ctx, query, topK)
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

	for rank, r := range vectorResults {
		scores[r.ID] += 1.0 / float64(h.rrfK+rank+1)
		results[r.ID] = r
	}

	for rank, r := range bm25Results {
		score := 1.0 / float64(h.rrfK+rank+1)

		// Boost for exact chunk name match with query terms
		nameLower := strings.ToLower(r.ChunkName)
		for _, term := range queryTerms {
			if len(term) > 2 && strings.Contains(nameLower, term) {
				score *= 1.5
				break
			}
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

	merged := make([]Result, 0, len(scores))
	for id, score := range scores {
		r := results[id]
		r.Score = score
		merged = append(merged, r)
	}

	sort.Slice(merged, func(i, j int) bool {
		return merged[i].Score > merged[j].Score
	})

	if len(merged) > topK {
		merged = merged[:topK]
	}

	return merged
}
