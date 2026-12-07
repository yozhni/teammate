package index

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/parser"
	"github.com/yozhni/teammate/internal/stack"
)

// ProjectIndexer orchestrates the full indexing pipeline.
type ProjectIndexer struct {
	fileCollector *FileCollector
	docCollector  *DocCollector
	parser        parser.Parser
	graphBuilder  *graph.Builder
	graphStore    *graph.Store
	chunkEmbedder *ChunkEmbedder
	backup        BackupService
	collectDocs   bool
	excludeDirs   []string
	indexPath     string
	hashes        *contentHashCache
	filterFiles   func([]string) []string
}

// CreateProjectIndexer creates a ProjectIndexer with all dependencies.
func CreateProjectIndexer(
	fileCollector *FileCollector,
	docCollector *DocCollector,
	p parser.Parser,
	graphBuilder *graph.Builder,
	graphStore *graph.Store,
	chunkEmbedder *ChunkEmbedder,
	backup BackupService,
	collectDocs bool,
	excludeDirs []string,
	indexPath string,
	filterFiles func([]string) []string,
) *ProjectIndexer {
	return &ProjectIndexer{
		fileCollector: fileCollector,
		docCollector:  docCollector,
		parser:        p,
		graphBuilder:  graphBuilder,
		graphStore:    graphStore,
		chunkEmbedder: chunkEmbedder,
		backup:        backup,
		collectDocs:   collectDocs,
		excludeDirs:   excludeDirs,
		indexPath:     indexPath,
		hashes:        loadContentHashCache(indexPath),
		filterFiles:   filterFiles,
	}
}

// Index runs the full indexing pipeline.
func (pi *ProjectIndexer) Index(ctx context.Context, root string) (*IndexStats, error) {
	start := time.Now()
	stats := &IndexStats{}

	// Phase 1: Backup
	logElapsed(start, "Backing up previous index...")
	if _, err := pi.backup.Backup(); err != nil {
		return nil, err
	}
	logElapsed(start, "Backup complete.")

	// Phase 2: Detect project stack
	pi.detectStack(root, stats, start)

	// Phase 3: Collect source files
	files, err := pi.fileCollector.CollectFiles(root)
	if err != nil {
		return nil, err
	}

	if pi.filterFiles != nil {
		files = pi.filterFiles(files)
	}
	logElapsed(start, "Found %d source files.", len(files))

	// Phase 4: Parse and build graph. A full index rebuilds the graph from
	// scratch. Clearing after collection means a collection error leaves the
	// previous graph intact, and call-site nodes from an older index layout
	// cannot survive the upgrade.
	if err := pi.graphStore.Clear(); err != nil {
		return nil, fmt.Errorf("clear graph: %w", err)
	}
	allTexts, allIDs, allMeta, parseErrors := pi.parseAndBuildGraph(ctx, files)
	stats.Files = len(files) - len(parseErrors)
	stats.Errors = append(stats.Errors, parseErrors...)
	logElapsed(start, "Parsed %d files, %d code chunks.", stats.Files, len(allTexts))

	// Phase 5: Embed and store code
	codeErrors := pi.chunkEmbedder.EmbedAndStore(ctx, allTexts, allIDs, allMeta, start)
	stats.Errors = append(stats.Errors, codeErrors...)
	if len(allTexts) > 0 {
		stats.Chunks = len(allTexts)
	}

	// Phase 6: Index documentation (optional)
	if pi.collectDocs {
		docChunkCount, docErrors := pi.indexDocs(ctx, root, start)
		stats.Errors = append(stats.Errors, docErrors...)
		stats.Chunks += docChunkCount
	}

	// Persist content hashes so unchanged files can be skipped on re-index.
	if err := pi.hashes.save(); err != nil {
		stats.Errors = append(stats.Errors, fmt.Sprintf("save content hashes: %v", err))
	}

	stats.Duration = time.Since(start)
	return stats, nil
}

// detectStack detects the project's technology stack and persists it. Detection
// failures are recorded as warnings and never abort indexing.
func (pi *ProjectIndexer) detectStack(root string, stats *IndexStats, start time.Time) {
	excludes := append(append([]string{}, pi.excludeDirs...), ".teammate")
	st, err := stack.Detect(root, excludes)
	if err != nil {
		stats.Errors = append(stats.Errors, fmt.Sprintf("detect stack: %v", err))
		return
	}
	if err := SaveStack(StackFilePath(pi.indexPath), st); err != nil {
		stats.Errors = append(stats.Errors, fmt.Sprintf("save stack: %v", err))
		return
	}
	if st.Summary != "" {
		logElapsed(start, "Detected stack: %s", st.Summary)
	}
}

// parseAndBuildGraph parses all source files and builds the code graph.
func (pi *ProjectIndexer) parseAndBuildGraph(ctx context.Context, files []string) ([]string, []string, []map[string]string, []string) {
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

		if err := pi.indexFile(path, &allTexts, &allIDs, &allMeta); err != nil {
			errors = append(errors, err.Error())
			continue
		}
	}
	return allTexts, allIDs, allMeta, errors
}

// indexFile parses a single file and extracts chunks and references.
func (pi *ProjectIndexer) indexFile(path string, texts *[]string, ids *[]string, meta *[]map[string]string) error {
	tree, src, lang, err := pi.parser.ParseFileAuto(path)
	if err != nil {
		return err
	}

	pi.hashes.set(path, src)

	chunks := parser.ExtractChunks(tree, src, lang)
	refs := parser.ExtractReferences(tree, src, lang, path)

	if err := pi.graphBuilder.BuildFromFile(chunks, refs, path); err != nil {
		return err
	}

	for i, chunk := range chunks {
		text := string(src[chunk.StartByte:chunk.EndByte])
		id := generateChunkID(path, i)

		*texts = append(*texts, text)
		*ids = append(*ids, id)
		*meta = append(*meta, map[string]string{
			KeyFilePath:  path,
			KeyChunkType: string(chunk.Type),
			KeyChunkName: chunk.Name,
			KeyLineStart: formatLine(chunk.StartRow + 1),
			KeyLineEnd:   formatLine(chunk.EndRow + 1),
			KeySnippet:   truncateSnippet(text, 500),
		})
	}

	return nil
}

// indexDocs collects and indexes documentation chunks.
func (pi *ProjectIndexer) indexDocs(ctx context.Context, root string, start time.Time) (int, []string) {
	logElapsed(start, "Collecting documentation...")
	docChunks := pi.docCollector.CollectDocs(root)
	logElapsed(start, "Found %d doc chunks.", len(docChunks))

	if len(docChunks) == 0 {
		return 0, nil
	}

	docTexts, docIDs, docMeta := PrepareDocChunks(docChunks)
	errors := pi.chunkEmbedder.EmbedAndStore(ctx, docTexts, docIDs, docMeta, start)

	return len(docTexts), errors
}

// generateChunkID creates a unique ID for a code chunk.
func generateChunkID(path string, index int) string {
	return path + ":" + formatInt(index)
}

// IndexFile re-indexes a single file: clears old chunks, then re-indexes.
// If the file's content is unchanged since the last index, it is skipped.
func (pi *ProjectIndexer) IndexFile(ctx context.Context, path string) error {
	content, ok := readForHash(path)
	if ok && pi.hashes.unchanged(path, content) {
		return nil
	}

	// Clear old data from all stores
	if err := pi.chunkEmbedder.RemoveByFilePath(ctx, path); err != nil {
		return fmt.Errorf("clear chunks for %s: %w", path, err)
	}
	if err := pi.graphStore.DeleteNodesByFilePath(path); err != nil {
		return fmt.Errorf("clear graph for %s: %w", path, err)
	}

	// Re-index the file
	var texts, ids []string
	var meta []map[string]string
	if err := pi.indexFile(path, &texts, &ids, &meta); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}

	if len(texts) > 0 {
		if errs := pi.chunkEmbedder.EmbedAndStore(ctx, texts, ids, meta, time.Now()); len(errs) > 0 {
			return fmt.Errorf("embed %s: %v", path, errs)
		}
	}

	if err := pi.hashes.save(); err != nil {
		return fmt.Errorf("save content hashes: %w", err)
	}

	return nil
}

// readForHash reads a file for content hashing, skipping files that are too
// large. The second return value reports whether the file was read.
func readForHash(path string) ([]byte, bool) {
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxHashFileSize {
		return nil, false
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return content, true
}

// formatLine formats a line number as a string.
func formatLine(line int) string {
	return formatInt(line)
}

// formatInt converts an integer to a string.
func formatInt(n int) string {
	if n == 0 {
		return "0"
	}
	result := ""
	for n > 0 {
		result = string(rune('0'+n%10)) + result
		n /= 10
	}
	return result
}

// truncateSnippet truncates a string to maxLen characters.
func truncateSnippet(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
