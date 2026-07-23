package index

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/parser"
)

const (
	defaultIndexPath  = ".teammate/index"
	defaultBackupPath = ".teammate/backups"
	defaultMaxBackups = 5
	defaultRRFK       = 60
)

type Indexer struct {
	parser       parser.Parser
	embedder     llm.Embedder
	vector       VectorStore
	bm25         BM25Index
	cache        *parser.TreeCache
	config       *config.Config
	backup       *BackupManager
	indexPath    string
	rrfK         int
	embedBatchSize int
	graphStore   *graph.Store
	graphBuilder *graph.Builder
	graphQuery   *graph.Query
}

func NewIndexer(cfg *config.Config) (*Indexer, error) {
	vector, err := NewChromemStore()
	if err != nil {
		return nil, fmt.Errorf("create vector store: %w", err)
	}

	indexPath := cfg.Indexing.IndexPath
	if indexPath == "" {
		indexPath = defaultIndexPath
	}
	backupPath := cfg.Indexing.BackupPath
	if backupPath == "" {
		backupPath = defaultBackupPath
	}

	bm25Path := filepath.Join(indexPath, "bm25")
	bm25, err := NewBleveIndex(bm25Path)
	if err != nil {
		return nil, fmt.Errorf("create bm25 index: %w", err)
	}

	timeout, _ := time.ParseDuration(cfg.LLM.EmbedTimeout)
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	embedder := llm.NewOllamaEmbedder(cfg.LLM.Model, cfg.LLM.OllamaURL, timeout)
	p := parser.New()
	cache := parser.NewTreeCache()

	maxBackups := cfg.Indexing.MaxBackups
	if maxBackups <= 0 {
		maxBackups = defaultMaxBackups
	}
	backup := NewBackupManager(indexPath, backupPath, maxBackups)

	embedBatchSize := cfg.LLM.EmbedBatchSize
	if embedBatchSize <= 0 {
		embedBatchSize = 32
	}

	graphStorePath := filepath.Join(indexPath, "graph.db")
	if err := os.MkdirAll(indexPath, 0700); err != nil {
		return nil, fmt.Errorf("create index directory: %w", err)
	}
	graphStore, err := graph.NewStore(graphStorePath)
	if err != nil {
		return nil, fmt.Errorf("create graph store: %w", err)
	}
	graphBuilder := graph.NewBuilder(graphStore)
	graphQuery := graph.NewQuery(graphStore)

	return &Indexer{
		parser:         p,
		embedder:       embedder,
		vector:         vector,
		bm25:           bm25,
		cache:          cache,
		config:         cfg,
		backup:         backup,
		indexPath:      indexPath,
		rrfK:           defaultRRFK,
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

	if _, err := idx.backup.Backup(); err != nil {
		return nil, fmt.Errorf("backup before index: %w", err)
	}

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

	if len(allTexts) > 0 {
		var allEmbeddings [][]float32
		batchSize := idx.embedBatchSize
		for i := 0; i < len(allTexts); i += batchSize {
			end := i + batchSize
			if end > len(allTexts) {
				end = len(allTexts)
			}
			batch, err := idx.embedder.Embed(ctx, allTexts[i:end])
			if err != nil {
				return nil, fmt.Errorf("embed chunks (batch %d-%d): %w", i, end, err)
			}
			allEmbeddings = append(allEmbeddings, batch...)
		}

		if err := idx.vector.Add(ctx, allIDs, allEmbeddings, allMeta); err != nil {
			return nil, fmt.Errorf("add to vector store: %w", err)
		}

		for i, id := range allIDs {
			if err := idx.bm25.Add(ctx, id, allTexts[i], allMeta[i]); err != nil {
				stats.Errors = append(stats.Errors, fmt.Sprintf("bm25 add %s: %v", id, err))
			}
		}

		stats.Chunks = len(allTexts)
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

	searcher := NewHybridSearcher(idx.vector, idx.bm25, idx.rrfK)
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
