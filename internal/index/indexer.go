package index

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/parser"
)

// Indexer orchestrates project-wide code indexing, embedding, and hybrid search.
type Indexer struct {
	config         *config.Config
	client         llm.LLMClient
	vector         VectorStore
	bm25           BM25Store
	cache          *parser.TreeCache
	backup         BackupService
	indexPath      string
	rrfK           int
	codeWeight     float64
	minSimilarity  float64
	embedBatchSize int
	graphStore     *graph.Store
	graphBuilder   *graph.Builder
	graphQuery     *graph.Query
	projectIdx     *ProjectIndexer
}

// CreateIndexer initializes an Indexer with all required subsystems from the given config.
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

	client, err := llm.CreateEmbedClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("create embed client: %w", err)
	}
	parserCfg := &parser.Config{
		MaxFileSize:     cfg.Parser.MaxFileSize,
		MaxCacheEntries: cfg.Parser.MaxCacheEntries,
	}
	p := parser.CreateParserWithConfig(parserCfg)
	cache := parser.CreateTreeCacheWithConfig(parserCfg)

	backup := CreateBackupManager(indexPath, cfg.Indexing.BackupPath, cfg.Indexing.MaxBackups, cfg.Indexing.BackupVersion, cfg.Parser.MaxFileSize)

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

	docCollector := CreateDocCollector(cfg.Indexing.ExcludeDirs, cfg.Parser.MaxFileSize)
	fileCollector := createFileCollector(cfg, docCollector)
	chunkEmbedder := CreateChunkEmbedder(client, vector, bm25, embedBatchSize)

	projectIdx := CreateProjectIndexer(
		fileCollector, docCollector, p, graphBuilder, graphStore, chunkEmbedder,
		backup, cfg.Indexing.CollectDocs, cfg.Indexing.ExcludeDirs, indexPath,
		filterTestFiles(cfg),
	)

	return &Indexer{
		config:         cfg,
		client:         client,
		vector:         vector,
		bm25:           bm25,
		cache:          cache,
		backup:         backup,
		indexPath:      indexPath,
		rrfK:           cfg.Indexing.RRFK,
		codeWeight:     cfg.Ranking.CodeWeight,
		minSimilarity:  cfg.Ranking.MinSimilarity,
		embedBatchSize: embedBatchSize,
		graphStore:     graphStore,
		graphBuilder:   graphBuilder,
		graphQuery:     graphQuery,
		projectIdx:     projectIdx,
	}, nil
}

// CloseIndex closes an indexer and logs a warning on error.
// Intended for use in defer statements where the error is non-critical.
func CloseIndex(idx *Indexer) {
	if err := idx.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: close indexer: %v\n", err)
	}
}

// IndexStats holds the results and metrics of a single indexing run.
type IndexStats struct {
	Files    int
	Chunks   int
	Duration time.Duration
	Errors   []string
}

// IndexProject walks the project tree, parses source files, and builds the search indexes.
func (idx *Indexer) IndexProject(ctx context.Context, root string) (*IndexStats, error) {
	return idx.projectIdx.Index(ctx, root)
}

// IndexFile re-indexes a single file: clears old chunks, then re-indexes.
func (idx *Indexer) IndexFile(ctx context.Context, path string) error {
	return idx.projectIdx.IndexFile(ctx, path)
}

// createFileCollector builds the source-file collector from config. Indexing
// and freshness checks share it, so they can never disagree about which files
// the index covers.
func createFileCollector(cfg *config.Config, docCollector *DocCollector) *FileCollector {
	fileExts := append([]string{}, cfg.Indexing.ExcludeExtensions...)
	fileExts = append(fileExts, docCollector.DocExtensions()...)
	return CreateFileCollector(cfg.Indexing.ExcludeDirs, fileExts)
}

// filterTestFiles returns a function that removes test files from a list using config patterns.
func filterTestFiles(cfg *config.Config) func([]string) []string {
	return func(files []string) []string {
		var filtered []string
		for _, path := range files {
			if !config.IsTestFile(path, cfg) {
				filtered = append(filtered, path)
			}
		}
		return filtered
	}
}

// Search performs a hybrid vector + BM25 search for the given query string.
func (idx *Indexer) Search(ctx context.Context, query string, topK int) ([]Result, error) {
	embeddings, err := idx.client.Embed(ctx, []string{query})
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	searcher := CreateHybridSearcher(idx.vector, idx.bm25, idx.rrfK, idx.codeWeight, idx.minSimilarity)
	return searcher.Search(ctx, query, embeddings[0], topK)
}

// Save persists both the vector and BM25 indexes to disk.
func (idx *Indexer) Save() error {
	vectorPath := filepath.Join(idx.indexPath, "vector")
	bm25Path := filepath.Join(idx.indexPath, "bm25")

	if err := idx.vector.Save(vectorPath); err != nil {
		return fmt.Errorf("save vector store: %w", err)
	}

	if err := idx.bm25.Save(bm25Path); err != nil {
		return fmt.Errorf("save bm25 index: %w", err)
	}

	return nil
}

// Load restores both the vector and BM25 indexes from disk.
func (idx *Indexer) Load() error {
	vectorPath := filepath.Join(idx.indexPath, "vector")
	bm25Path := filepath.Join(idx.indexPath, "bm25")

	if err := idx.vector.Load(vectorPath); err != nil {
		return fmt.Errorf("load vector store: %w", err)
	}

	if err := idx.bm25.Load(bm25Path); err != nil {
		return fmt.Errorf("load bm25 index: %w", err)
	}

	return nil
}

// Close releases all resources held by the indexer.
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

// GraphQuery returns the graph query interface for code relationship lookups.
func (idx *Indexer) GraphQuery() *graph.Query {
	return idx.graphQuery
}

// StackPath returns the path to the persisted project stack file.
func (idx *Indexer) StackPath() string {
	return StackFilePath(idx.indexPath)
}

// GraphBuilder returns the graph builder interface for constructing code relationships.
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

func embedWithProgress(ctx context.Context, client llm.LLMClient, texts []string, batchSize int, label string, start time.Time) ([][]float32, error) {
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
		batch, err := client.Embed(ctx, texts[i:end])
		if err != nil {
			return nil, err
		}
		allEmbeddings = append(allEmbeddings, batch...)
	}
	return allEmbeddings, nil
}
