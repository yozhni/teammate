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

// Indexer orchestrates project-wide code indexing, embedding, and hybrid search.
type Indexer struct {
	parser         parser.Parser
	embedder       llm.Embedder
	vector         VectorStore
	bm25           BM25Index
	cache          *parser.TreeCache
	config         *config.Config
	backup         BackupService
	indexPath      string
	rrfK           int
	codeWeight     float64
	minSimilarity  float64
	embedBatchSize int
	graphStore     *graph.Store
	graphBuilder   *graph.Builder
	graphQuery     *graph.Query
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

	timeout, err := time.ParseDuration(cfg.LLM.EmbedTimeout)
	if err != nil || timeout == 0 {
		timeout = 5 * time.Minute
	}
	embedder := llm.CreateOllamaEmbedder(cfg.LLM.Model, cfg.LLM.OllamaURL, timeout)
	parserCfg := &parser.Config{
		MaxFileSize:     cfg.Parser.MaxFileSize,
		MaxCacheEntries: cfg.Parser.MaxCacheEntries,
	}
	p := parser.CreateParserWithConfig(parserCfg)
	cache := parser.CreateTreeCacheWithConfig(parserCfg)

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
	start := time.Now()
	stats := &IndexStats{}

	logElapsed(start, "Backing up previous index...")
	if _, err := idx.backup.Backup(); err != nil {
		return nil, fmt.Errorf("backup before index: %w", err)
	}
	logElapsed(start, "Backup complete.")

	files, err := idx.collectSourceFiles(root)
	if err != nil {
		return nil, fmt.Errorf("walk directory: %w", err)
	}
	logElapsed(start, "Found %d source files.", len(files))

	allTexts, allIDs, allMeta, parseErrors := idx.parseAndBuildGraph(ctx, files)
	stats.Files = len(files) - len(parseErrors)
	stats.Errors = append(stats.Errors, parseErrors...)
	logElapsed(start, "Parsed %d files, %d code chunks.", stats.Files, len(allTexts))

	codeErrors := idx.embedAndStoreCode(ctx, allTexts, allIDs, allMeta, start)
	stats.Errors = append(stats.Errors, codeErrors...)
	if len(allTexts) > 0 {
		stats.Chunks = len(allTexts)
	}

	if idx.config.Indexing.CollectDocs {
		docChunkCount, docErrors := idx.indexDocChunks(ctx, root, start)
		stats.Errors = append(stats.Errors, docErrors...)
		stats.Chunks += docChunkCount
	}

	stats.Duration = time.Since(start)
	return stats, nil
}

// collectSourceFiles walks the root directory and returns paths to source files,
// excluding configured directories and test files.
func (idx *Indexer) collectSourceFiles(root string) ([]string, error) {
	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if idx.isExcludedDir(path) {
			return nil
		}
		if idx.isTestFile(path) {
			return nil
		}
		if idx.isSourceFile(path) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// isExcludedDir returns true if the path contains any excluded directory name.
func (idx *Indexer) isExcludedDir(path string) bool {
	for _, exclude := range idx.config.Indexing.ExcludeDirs {
		if strings.Contains(path, exclude) {
			return true
		}
	}
	return false
}

// isTestFile returns true if the path is a test file for any supported language.
func (idx *Indexer) isTestFile(path string) bool {
	base := filepath.Base(path)
	return strings.HasSuffix(base, "_test.go") ||
		strings.HasSuffix(base, "_test.py") ||
		strings.HasSuffix(base, ".test.js") ||
		strings.HasSuffix(base, ".test.ts") ||
		strings.HasSuffix(base, "_test.rs") ||
		strings.HasSuffix(base, "Test.java")
}

// isSourceFile returns true if the path has a supported source file extension.
func (idx *Indexer) isSourceFile(path string) bool {
	ext := filepath.Ext(path)
	return ext == ".go" || ext == ".py" || ext == ".js" ||
		ext == ".ts" || ext == ".rs" || ext == ".java"
}

// parseAndBuildGraph parses all source files, builds the code graph, and returns
// the extracted texts, IDs, and metadata for indexing.
func (idx *Indexer) parseAndBuildGraph(ctx context.Context, files []string) ([]string, []string, []map[string]string, []string) {
	var allTexts []string
	var allIDs []string
	var allMeta []map[string]string
	var errors []string

	for _, path := range files {
		select {
		case <-ctx.Done():
			return nil, nil, nil, []string{ctx.Err().Error()}
		default:
		}

		if err := idx.indexFile(path, &allTexts, &allIDs, &allMeta); err != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", path, err))
			continue
		}
	}
	return allTexts, allIDs, allMeta, errors
}

// embedAndStoreCode embeds code chunks and stores them in vector and BM25 indexes.
func (idx *Indexer) embedAndStoreCode(ctx context.Context, allTexts, allIDs []string, allMeta []map[string]string, start time.Time) []string {
	if len(allTexts) == 0 {
		return nil
	}

	var errors []string

	logElapsed(start, "Embedding %d code chunks (%d per batch)...", len(allTexts), idx.embedBatchSize)
	allEmbeddings, err := embedWithProgress(ctx, idx.embedder, allTexts, idx.embedBatchSize, "Embedded", start)
	if err != nil {
		return []string{fmt.Sprintf("embed chunks: %v", err)}
	}

	logElapsed(start, "Storing code chunks in vector + BM25...")
	if err := idx.vector.Add(ctx, allIDs, allEmbeddings, allMeta); err != nil {
		return []string{fmt.Sprintf("add to vector store: %v", err)}
	}

	for i, id := range allIDs {
		if err := idx.bm25.Add(ctx, id, allTexts[i], allMeta[i]); err != nil {
			errors = append(errors, fmt.Sprintf("bm25 add %s: %v", id, err))
		}
	}

	logElapsed(start, "Code index complete.")
	return errors
}

// indexDocChunks collects documentation, embeds it, and stores it in the indexes.
// Returns the number of doc chunks added and any errors encountered.
func (idx *Indexer) indexDocChunks(ctx context.Context, root string, start time.Time) (int, []string) {
	logElapsed(start, "Collecting documentation...")
	docChunks := idx.collectDocs(root)
	logElapsed(start, "Found %d doc chunks.", len(docChunks))

	if len(docChunks) == 0 {
		return 0, nil
	}

	docTexts, docIDs, docMeta := prepareDocChunks(docChunks)

	logElapsed(start, "Embedding %d doc chunks (%d per batch)...", len(docTexts), idx.embedBatchSize)
	docEmbeddings, err := embedWithProgress(ctx, idx.embedder, docTexts, idx.embedBatchSize, "Embedded", start)
	if err != nil {
		return 0, []string{fmt.Sprintf("embed docs: %v", err)}
	}

	var errors []string
	if len(docEmbeddings) == len(docTexts) {
		logElapsed(start, "Storing doc chunks in vector + BM25...")
		if err := idx.vector.Add(ctx, docIDs, docEmbeddings, docMeta); err != nil {
			errors = append(errors, fmt.Sprintf("vector add docs: %v", err))
		}

		for i, id := range docIDs {
			if err := idx.bm25.Add(ctx, id, docTexts[i], docMeta[i]); err != nil {
				errors = append(errors, fmt.Sprintf("bm25 add doc %s: %v", id, err))
			}
		}
	}

	return len(docTexts), errors
}

// prepareDocChunks converts doc chunks into parallel slices of texts, IDs, and metadata.
func prepareDocChunks(docChunks []docs.DocChunk) ([]string, []string, []map[string]string) {
	docTexts := make([]string, 0, len(docChunks))
	docIDs := make([]string, 0, len(docChunks))
	docMeta := make([]map[string]string, 0, len(docChunks))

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

	return docTexts, docIDs, docMeta
}

func (idx *Indexer) indexFile(path string, texts *[]string, ids *[]string, meta *[]map[string]string) error {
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

// Search performs a hybrid vector + BM25 search for the given query string.
func (idx *Indexer) Search(ctx context.Context, query string, topK int) ([]Result, error) {
	embeddings, err := idx.embedder.Embed(ctx, []string{query})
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

	newBM25, err := idx.bm25.Save(bm25Path)
	if err != nil {
		return fmt.Errorf("save bm25 index: %w", err)
	}
	idx.bm25 = newBM25

	return nil
}

// Load restores both the vector and BM25 indexes from disk.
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

	extToCollectors := buildExtCollectorMap()

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if idx.isExcludedDir(path) {
			return nil
		}

		collectors := findCollectorsForFile(path, extToCollectors)
		if len(collectors) == 0 {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		chunks := collectFromFile(root, path, content, collectors)
		allChunks = append(allChunks, chunks...)
		return nil
	})

	if err != nil {
		return nil
	}

	return allChunks
}

// buildExtCollectorMap builds a mapping from file extensions and names to their data collectors.
func buildExtCollectorMap() map[string][]docs.DataCollector {
	extToCollectors := make(map[string][]docs.DataCollector)
	for _, c := range docs.All() {
		for _, ext := range c.Extensions() {
			extToCollectors[ext] = append(extToCollectors[ext], c)
		}
	}
	return extToCollectors
}

// findCollectorsForFile finds all data collectors that handle the given file,
// matching by full filename, extension, or filename contains.
func findCollectorsForFile(path string, extToCollectors map[string][]docs.DataCollector) []docs.DataCollector {
	base := filepath.Base(path)
	ext := filepath.Ext(path)
	var collectors []docs.DataCollector

	collectors = append(collectors, lookupCollectors(extToCollectors, base)...)

	if ext != "" {
		collectors = append(collectors, lookupCollectors(extToCollectors, ext)...)
	}

	for _, c := range docs.All() {
		if matchesCollector(base, c) && !collectorAlreadyAdded(collectors, c) {
			collectors = append(collectors, c)
		}
	}

	return collectors
}

// lookupCollectors returns collectors matching a key in the map.
func lookupCollectors(m map[string][]docs.DataCollector, key string) []docs.DataCollector {
	if cs, ok := m[key]; ok {
		return cs
	}
	return nil
}

// matchesCollector checks if a filename matches any extension pattern of a collector.
func matchesCollector(base string, c docs.DataCollector) bool {
	for _, pattern := range c.Extensions() {
		if !strings.Contains(pattern, ".") && base == pattern {
			return true
		}
		if strings.Contains(base, pattern) {
			return true
		}
	}
	return false
}

// collectorAlreadyAdded checks if a collector with the given name is already in the list.
func collectorAlreadyAdded(collectors []docs.DataCollector, c docs.DataCollector) bool {
	for _, existing := range collectors {
		if existing.Name() == c.Name() {
			return true
		}
	}
	return false
}

// collectFromFile reads a file and collects doc chunks from all matching collectors.
func collectFromFile(root, path string, content []byte, collectors []docs.DataCollector) []docs.DocChunk {
	relPath, err := filepath.Rel(root, path)
	if err != nil {
		relPath = path
	}
	var chunks []docs.DocChunk
	for _, c := range collectors {
		fileChunks, err := c.Collect(relPath, content)
		if err != nil {
			continue
		}
		chunks = append(chunks, fileChunks...)
	}
	return chunks
}
