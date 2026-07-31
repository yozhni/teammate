package index

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/docs"
	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/parser"
)

type Indexer struct {
	parser       parser.Parser
	embedder     llm.Embedder
	vector       VectorStore
	bm25         BM25Index
	cache        *parser.TreeCache
	config       *config.Config
	backup       BackupService
	indexPath    string
	rrfK         int
	codeWeight   float64
	minSimilarity float64
	embedBatchSize int
	graphStore   *graph.Store
	graphBuilder *graph.Builder
	graphQuery   *graph.Query
}

func CreateIndexer(cfg *config.Config) (*Indexer, error) {
	vector, err := CreateChromemStore()
	if err != nil {
		return nil, fmt.Errorf("create vector store: %w", err)
	}

	indexPath := cfg.Indexing.IndexPath

	bm25Path := filepath.Join(indexPath, "bm25")
	bm25, err := CreateBleveIndex(bm25Path)
	if err != nil {
		return nil, fmt.Errorf("create bm25 index: %w", err)
	}

	timeout, _ := time.ParseDuration(cfg.LLM.EmbedTimeout)
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	embedder := llm.CreateOllamaEmbedder(cfg.LLM.Model, cfg.LLM.OllamaURL, timeout)
	p := parser.CreateParser()
	cache := parser.CreateTreeCache()

	backup := CreateBackupManager(indexPath, cfg.Indexing.BackupPath, cfg.Indexing.MaxBackups, cfg.Indexing.BackupVersion)

	embedBatchSize := cfg.LLM.EmbedBatchSize
	if embedBatchSize <= 0 {
		embedBatchSize = 32
	}

	graphStorePath := filepath.Join(indexPath, "graph.db")
	if err := os.MkdirAll(indexPath, 0700); err != nil {
		return nil, fmt.Errorf("create index directory: %w", err)
	}
	graphStore, err := graph.CreateStore(graphStorePath)
	if err != nil {
		return nil, fmt.Errorf("create graph store: %w", err)
	}
	graphBuilder := graph.CreateBuilder(graphStore)
	graphQuery := graph.CreateQuery(graphStore)

	return &Indexer{
		parser:         p,
		embedder:       embedder,
		vector:         vector,
		bm25:           bm25,
		cache:          cache,
		config:         cfg,
		backup:         backup,
		indexPath:      indexPath,
		rrfK:           cfg.Indexing.RRFK,
		codeWeight:     cfg.Ranking.CodeWeight,
		minSimilarity:  cfg.Ranking.MinSimilarity,
		embedBatchSize: embedBatchSize,
		graphStore:     graphStore,
		graphBuilder:   graphBuilder,
		graphQuery:     graphQuery,
	}, nil
}

type IndexStats struct {
	Files     int
	Chunks    int
	Duration  time.Duration
	Errors    []string
}

func (idx *Indexer) IndexProject(ctx context.Context, root string) (*IndexStats, error) {
	start := time.Now()
	stats := &IndexStats{}

	logElapsed(start, "Backing up previous index...")
	if _, err := idx.backup.Backup(); err != nil {
		return nil, fmt.Errorf("backup before index: %w", err)
	}
	logElapsed(start, "Backup complete.")

	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}

		for _, exclude := range idx.config.Indexing.ExcludeDirs {
			if strings.Contains(path, exclude) {
				return nil
			}
		}

		base := filepath.Base(path)
		if strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, "_test.py") || strings.HasSuffix(base, ".test.js") || strings.HasSuffix(base, ".test.ts") || strings.HasSuffix(base, "_test.rs") || strings.HasSuffix(base, "Test.java") {
			return nil
		}

		ext := filepath.Ext(path)
		if ext == ".go" || ext == ".py" || ext == ".js" || ext == ".ts" || ext == ".rs" || ext == ".java" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk directory: %w", err)
	}
	logElapsed(start, "Found %d source files.", len(files))

	logElapsed(start, "Parsing files and building graph...")

	var allTexts []string
	var allIDs []string
	var allMeta []map[string]string

	for _, path := range files {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		if err := idx.indexFile(ctx, path, &allTexts, &allIDs, &allMeta); err != nil {
			stats.Errors = append(stats.Errors, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		stats.Files++
	}
	logElapsed(start, "Parsed %d files, %d code chunks.", stats.Files, len(allTexts))

	if len(allTexts) > 0 {
		logElapsed(start, "Embedding %d code chunks (%d per batch)...", len(allTexts), idx.embedBatchSize)
		allEmbeddings, err := embedWithProgress(ctx, idx.embedder, allTexts, idx.embedBatchSize, "Embedded", start)
		if err != nil {
			return nil, fmt.Errorf("embed chunks: %w", err)
		}

		logElapsed(start, "Storing code chunks in vector + BM25...")
		if err := idx.vector.Add(ctx, allIDs, allEmbeddings, allMeta); err != nil {
			return nil, fmt.Errorf("add to vector store: %w", err)
		}

		for i, id := range allIDs {
			if err := idx.bm25.Add(ctx, id, allTexts[i], allMeta[i]); err != nil {
				stats.Errors = append(stats.Errors, fmt.Sprintf("bm25 add %s: %v", id, err))
			}
		}

		stats.Chunks = len(allTexts)
		logElapsed(start, "Code index complete.")
	}

	// Collect documentation if enabled
	if idx.config.Indexing.CollectDocs {
		logElapsed(start, "Collecting documentation...")
		docChunks := idx.collectDocs(root)
		logElapsed(start, "Found %d doc chunks.", len(docChunks))
		if len(docChunks) > 0 {
			var docTexts []string
			var docIDs []string
			var docMeta []map[string]string

			for i, chunk := range docChunks {
				id := fmt.Sprintf("doc:%s:%d", chunk.Source, i)
				docTexts = append(docTexts, chunk.Content)
				docIDs = append(docIDs, id)

				meta := map[string]string{
					"file_path":  chunk.Source,
					"chunk_type": chunk.ChunkType,
					"chunk_name": chunk.Name,
					"line_start": fmt.Sprintf("%d", chunk.LineStart),
					"line_end":   fmt.Sprintf("%d", chunk.LineEnd),
					"snippet":    chunk.Content[:min(500, len(chunk.Content))],
				}
				for k, v := range chunk.Metadata {
					meta[k] = v
				}
				docMeta = append(docMeta, meta)
			}

			// Embed doc chunks
			logElapsed(start, "Embedding %d doc chunks (%d per batch)...", len(docTexts), idx.embedBatchSize)
			docEmbeddings, err := embedWithProgress(ctx, idx.embedder, docTexts, idx.embedBatchSize, "Embedded", start)
			if err != nil {
				stats.Errors = append(stats.Errors, fmt.Sprintf("embed docs: %v", err))
			}

			if len(docEmbeddings) == len(docTexts) {
				logElapsed(start, "Storing doc chunks in vector + BM25...")
				if err := idx.vector.Add(ctx, docIDs, docEmbeddings, docMeta); err != nil {
					stats.Errors = append(stats.Errors, fmt.Sprintf("vector add docs: %v", err))
				}

				for i, id := range docIDs {
					if err := idx.bm25.Add(ctx, id, docTexts[i], docMeta[i]); err != nil {
						stats.Errors = append(stats.Errors, fmt.Sprintf("bm25 add doc %s: %v", id, err))
					}
				}
			}

			stats.Chunks += len(docTexts)
		}
	}

	stats.Duration = time.Since(start)
	return stats, nil
}

func (idx *Indexer) indexFile(ctx context.Context, path string, texts *[]string, ids *[]string, meta *[]map[string]string) error {
	tree, src, lang, err := idx.parser.ParseFileAuto(path)
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}

	chunks := parser.ExtractChunks(tree, src, lang)

	refs := parser.ExtractReferences(tree, src, lang, path)

	err = idx.graphBuilder.BuildFromFile(chunks, refs, path)
	if err != nil {
		return fmt.Errorf("build graph: %w", err)
	}

	for i, chunk := range chunks {
		text := string(src[chunk.StartByte:chunk.EndByte])
		id := fmt.Sprintf("%s:%d", path, i)

		*texts = append(*texts, text)
		*ids = append(*ids, id)
		*meta = append(*meta, map[string]string{
			"file_path":  path,
			"chunk_type": string(chunk.Type),
			"chunk_name": chunk.Name,
			"line_start": fmt.Sprintf("%d", chunk.StartRow+1),
			"line_end":   fmt.Sprintf("%d", chunk.EndRow+1),
			"snippet":    text[:min(500, len(text))],
		})
	}

	return nil
}

func (idx *Indexer) Search(ctx context.Context, query string, topK int) ([]Result, error) {
	embeddings, err := idx.embedder.Embed(ctx, []string{query})
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	searcher := CreateHybridSearcher(idx.vector, idx.bm25, idx.rrfK, idx.codeWeight, idx.minSimilarity)
	return searcher.Search(ctx, query, embeddings[0], topK)
}

func (idx *Indexer) Save() error {
	vectorPath := filepath.Join(idx.indexPath, "vector")
	bm25Path := filepath.Join(idx.indexPath, "bm25")

	if err := idx.vector.Save(vectorPath); err != nil {
		return fmt.Errorf("save vector store: %w", err)
	}

	newBM25, err := idx.bm25.Save(bm25Path)
	if err != nil {
		return fmt.Errorf("save bm25 index: %w", err)
	}
	idx.bm25 = newBM25

	return nil
}

func (idx *Indexer) Load() error {
	vectorPath := filepath.Join(idx.indexPath, "vector")
	bm25Path := filepath.Join(idx.indexPath, "bm25")

	if err := idx.vector.Load(vectorPath); err != nil {
		return fmt.Errorf("load vector store: %w", err)
	}

	newBM25, err := idx.bm25.Load(bm25Path)
	if err != nil {
		return fmt.Errorf("load bm25 index: %w", err)
	}
	idx.bm25 = newBM25

	return nil
}

func (idx *Indexer) Close() error {
	var firstErr error
	if idx.bm25 != nil {
		if err := idx.bm25.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if idx.graphStore != nil {
		if err := idx.graphStore.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (idx *Indexer) GraphQuery() *graph.Query {
	return idx.graphQuery
}

func (idx *Indexer) GraphBuilder() *graph.Builder {
	return idx.graphBuilder
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func logElapsed(start time.Time, format string, args ...interface{}) {
	elapsed := time.Since(start)
	minutes := int(elapsed.Minutes())
	seconds := int(elapsed.Seconds()) % 60
	ms := int(elapsed.Milliseconds()) % 1000
	prefix := fmt.Sprintf("[%02d:%02d.%03d] ", minutes, seconds, ms)
	fmt.Fprintf(os.Stderr, prefix+format+"\n", args...)
}

func embedWithProgress(ctx context.Context, embedder llm.Embedder, texts []string, batchSize int, label string, start time.Time) ([][]float32, error) {
	var allEmbeddings [][]float32
	totalBatches := (len(texts) + batchSize - 1) / batchSize
	for i := 0; i < len(texts); i += batchSize {
		end := i + batchSize
		if end > len(texts) {
			end = len(texts)
		}
		batchNum := i/batchSize + 1
		if batchNum%10 == 0 || batchNum == totalBatches {
			logElapsed(start, "  %s %d/%d chunks...", label, end, len(texts))
		}
		batch, err := embedder.Embed(ctx, texts[i:end])
		if err != nil {
			return nil, err
		}
		allEmbeddings = append(allEmbeddings, batch...)
	}
	return allEmbeddings, nil
}

func (idx *Indexer) collectDocs(root string) []docs.DocChunk {
	var allChunks []docs.DocChunk

	// Build extension -> collector mapping
	extToCollectors := make(map[string][]docs.DataCollector)
	for _, c := range docs.All() {
		for _, ext := range c.Extensions() {
			extToCollectors[ext] = append(extToCollectors[ext], c)
		}
	}

	// Walk project for doc files
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}

		for _, exclude := range idx.config.Indexing.ExcludeDirs {
			if strings.Contains(path, exclude) {
				return nil
			}
		}

		// Check if any collector handles this file
		base := filepath.Base(path)
		var collectors []docs.DataCollector

		// Check by full filename (for patterns like "Dockerfile", "Makefile")
		if cs, ok := extToCollectors[base]; ok {
			collectors = append(collectors, cs...)
		}

		// Check by extension
		ext := filepath.Ext(path)
		if ext != "" {
			if cs, ok := extToCollectors[ext]; ok {
				collectors = append(collectors, cs...)
			}
		}

		// Check by filename contains (for go.mod, package.json, etc.)
		for _, c := range docs.All() {
			for _, pattern := range c.Extensions() {
				if !strings.Contains(pattern, ".") && base == pattern {
					// Already matched by full filename above
					continue
				}
				if strings.Contains(base, pattern) {
					// Avoid duplicates
					found := false
					for _, existing := range collectors {
						if existing.Name() == c.Name() {
							found = true
							break
						}
					}
					if !found {
						collectors = append(collectors, c)
					}
				}
			}
		}

		if len(collectors) == 0 {
			return nil
		}

		// Read file content
		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		// Collect from each matching collector
		relPath, _ := filepath.Rel(root, path)
		for _, c := range collectors {
			chunks, err := c.Collect(relPath, content)
			if err != nil {
				continue
			}
			allChunks = append(allChunks, chunks...)
		}

		return nil
	})

	if err != nil {
		return nil
	}

	return allChunks
}
