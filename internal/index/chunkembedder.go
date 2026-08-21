package index

import (
	"context"
	"fmt"
	"time"

	"github.com/yozhni/teammate/internal/docs"
	"github.com/yozhni/teammate/internal/llm"
)

// ChunkEmbedder handles embedding and storing chunks in vector + BM25 stores.
type ChunkEmbedder struct {
	client         llm.OllamaClient
	vector         VectorStore
	bm25           BM25Store
	embedBatchSize int
}

// RemoveByFilePath deletes all chunks for the given file path from vector + BM25.
func (ce *ChunkEmbedder) RemoveByFilePath(ctx context.Context, filePath string) error {
	if err := ce.vector.DeleteByFilePath(ctx, filePath); err != nil {
		return fmt.Errorf("vector delete by file path: %w", err)
	}
	if err := ce.bm25.DeleteByFilePath(filePath); err != nil {
		return fmt.Errorf("bm25 delete by file path: %w", err)
	}
	return nil
}

// CreateChunkEmbedder creates a ChunkEmbedder with the given dependencies.
func CreateChunkEmbedder(client llm.OllamaClient, vector VectorStore, bm25 BM25Store, batchSize int) *ChunkEmbedder {
	if batchSize <= 0 {
		batchSize = 32
	}
	return &ChunkEmbedder{
		client:         client,
		vector:         vector,
		bm25:           bm25,
		embedBatchSize: batchSize,
	}
}

// EmbedAndStore embeds texts and stores them in vector + BM25.
func (ce *ChunkEmbedder) EmbedAndStore(ctx context.Context, texts, ids []string, meta []map[string]string, start time.Time) []string {
	if len(texts) == 0 {
		return nil
	}

	var errors []string

	logElapsed(start, "Embedding %d chunks (%d per batch)...", len(texts), ce.embedBatchSize)
	allEmbeddings, err := embedWithProgress(ctx, ce.client, texts, ce.embedBatchSize, "Embedded", start)
	if err != nil {
		return []string{fmt.Sprintf("embed chunks: %v", err)}
	}

	logElapsed(start, "Storing chunks in vector + BM25...")
	if err := ce.vector.Add(ctx, ids, allEmbeddings, meta); err != nil {
		return []string{fmt.Sprintf("add to vector store: %v", err)}
	}

	for i, id := range ids {
		if err := ce.bm25.Add(ctx, id, texts[i], meta[i]); err != nil {
			errors = append(errors, fmt.Sprintf("bm25 add %s: %v", id, err))
		}
	}

	logElapsed(start, "Index complete.")
	return errors
}

// PrepareDocChunks converts doc chunks into parallel slices of texts, IDs, and metadata.
func PrepareDocChunks(docChunks []docs.DocChunk) ([]string, []string, []map[string]string) {
	docTexts := make([]string, 0, len(docChunks))
	docIDs := make([]string, 0, len(docChunks))
	docMeta := make([]map[string]string, 0, len(docChunks))

	for i, chunk := range docChunks {
		id := fmt.Sprintf("doc:%s:%d", chunk.Source, i)
		docTexts = append(docTexts, chunk.Content)
		docIDs = append(docIDs, id)

		meta := map[string]string{
			KeyFilePath:  chunk.Source,
			KeyChunkType: chunk.ChunkType,
			KeyChunkName: chunk.Name,
			KeyLineStart: fmt.Sprintf("%d", chunk.LineStart),
			KeyLineEnd:   fmt.Sprintf("%d", chunk.LineEnd),
			KeySnippet:   chunk.Content[:min(500, len(chunk.Content))],
		}
		for k, v := range chunk.Metadata {
			meta[k] = v
		}
		docMeta = append(docMeta, meta)
	}

	return docTexts, docIDs, docMeta
}
