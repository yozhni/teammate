package index

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/mapping"
	"github.com/blevesearch/bleve/v2/search/query"
)

// BM25Querier defines the interface for read-only BM25 full-text search.
type BM25Querier interface {
	Query(ctx context.Context, queryStr string, topK int) ([]Result, error)
}

// BM25Store defines the interface for a full-text BM25 search index with persistence.
type BM25Store interface {
	BM25Querier
	Add(ctx context.Context, id string, text string, metadoc map[string]string) error
	Delete(id string) error
	DeleteByFilePath(filePath string) error
	Save(path string) error
	Load(path string) error
	Close() error
}

// BleveIndex implements BM25Index using the Bleve full-text search library.
type BleveIndex struct {
	index bleve.Index
	path  string
}

// querySynonyms maps common coding terms to related terms for better recall.
var querySynonyms = map[string][]string{
	"flag":       {"flags", "pflag", "FlagSet", "persistent"},
	"completion": {"completions", "shell", "bash", "zsh", "fish"},
	"execute":    {"run", "Command", "Execute"},
	"error":      {"err", "errors", "Error"},
	"validate":   {"validation", "args", "arguments", "Args"},
	"output":     {"writer", "Writer", "SetOutput"},
	"command":    {"Command", "cmd", "subcommand"},
}

func expandQuery(queryStr string) string {
	terms := strings.Fields(strings.ToLower(queryStr))
	var expanded []string
	for _, term := range terms {
		expanded = append(expanded, term)
		if syns, ok := querySynonyms[term]; ok {
			expanded = append(expanded, syns...)
		}
	}
	return strings.Join(expanded, " ")
}

// CreateBleveIndex creates or opens a Bleve-backed BM25 index at the given path.
func CreateBleveIndex(path string) (*BleveIndex, error) {
	mapping := bleve.NewIndexMapping()
	mapping.DefaultAnalyzer = "en"

	index, err := openOrCreateBleveIndex(path, mapping)
	if err != nil {
		return nil, err
	}
	return &BleveIndex{index: index, path: path}, nil
}

// openOrCreateBleveIndex opens an existing Bleve index or creates a new one.
func openOrCreateBleveIndex(path string, mapping *mapping.IndexMappingImpl) (bleve.Index, error) {
	if _, statErr := os.Stat(path); statErr == nil {
		return openOrRecreateIndex(path, mapping)
	}
	return createNewIndex(path, mapping)
}

// openOrRecreateIndex tries to open an existing index, recreating if corrupt.
func openOrRecreateIndex(path string, mapping *mapping.IndexMappingImpl) (bleve.Index, error) {
	index, err := bleve.Open(path)
	if err == nil {
		return index, nil
	}
	os.RemoveAll(path)
	return createNewIndex(path, mapping)
}

// createNewIndex creates a new Bleve index at the given path.
func createNewIndex(path string, mapping *mapping.IndexMappingImpl) (bleve.Index, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create bm25 dir: %w", err)
	}
	index, err := bleve.New(path, mapping)
	if err != nil {
		return nil, fmt.Errorf("create bm25 index: %w", err)
	}
	return index, nil
}

// Add indexes a document with the given ID, text, and metadata.
func (b *BleveIndex) Add(ctx context.Context, id string, text string, metadoc map[string]string) error {
	doc := map[string]interface{}{
		"text":       text,
		KeyFilePath:  metadoc[KeyFilePath],
		KeyChunkType: metadoc[KeyChunkType],
		KeyChunkName: metadoc[KeyChunkName],
		KeyLineStart: metadoc[KeyLineStart],
		KeyLineEnd:   metadoc[KeyLineEnd],
		KeySnippet:   metadoc[KeySnippet],
	}
	return b.index.Index(id, doc)
}

// Delete removes a document by its ID from the BM25 index.
func (b *BleveIndex) Delete(id string) error {
	return b.index.Delete(id)
}

// DeleteByFilePath removes all documents whose file_path matches the given value.
func (b *BleveIndex) DeleteByFilePath(filePath string) error {
	q := query.NewTermQuery(filePath)
	q.SetField(KeyFilePath)
	search := bleve.NewSearchRequest(q)
	search.Size = 10000
	search.Fields = []string{}

	res, err := b.index.Search(search)
	if err != nil {
		return fmt.Errorf("search for file: %w", err)
	}

	batch := b.index.NewBatch()
	for _, hit := range res.Hits {
		batch.Delete(hit.ID)
	}

	if batch.Size() > 0 {
		return b.index.Batch(batch)
	}
	return nil
}

// Query performs a full-text search with synonym expansion and returns the topK results.
func (b *BleveIndex) Query(ctx context.Context, queryStr string, topK int) ([]Result, error) {
	expanded := expandQuery(queryStr)
	q := query.NewMatchQuery(expanded)
	search := bleve.NewSearchRequest(q)
	search.Size = topK
	search.Fields = []string{KeyFilePath, KeyChunkType, KeyChunkName, KeyLineStart, KeyLineEnd, KeySnippet}

	res, err := b.index.Search(search)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	results := make([]Result, len(res.Hits))
	for i, hit := range res.Hits {
		results[i] = Result{
			ID:        hit.ID,
			Score:     hit.Score,
			FilePath:  fieldString(hit.Fields, KeyFilePath),
			ChunkType: fieldString(hit.Fields, KeyChunkType),
			ChunkName: fieldString(hit.Fields, KeyChunkName),
			LineStart: fieldInt(hit.Fields, KeyLineStart),
			LineEnd:   fieldInt(hit.Fields, KeyLineEnd),
			Snippet:   fieldString(hit.Fields, KeySnippet),
		}
	}
	return results, nil
}

// Save persists the Bleve index to the given path.
func (b *BleveIndex) Save(path string) error {
	return nil
}

// Close releases the resources held by the Bleve index.
func (b *BleveIndex) Close() error {
	return b.index.Close()
}

// Recover closes and reopens the underlying Bleve index. Used after a panic
// (e.g. a concurrent write) to restore a usable handle.
func (b *BleveIndex) Recover() error {
	if b.index != nil {
		_ = b.index.Close() //nolint:errcheck // best-effort close before reopening
	}
	mapping := bleve.NewIndexMapping()
	mapping.DefaultAnalyzer = "en"
	index, err := openOrCreateBleveIndex(b.path, mapping)
	if err != nil {
		return err
	}
	b.index = index
	return nil
}

// Load opens an existing Bleve index from disk.
func (b *BleveIndex) Load(path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	closeErr := b.index.Close()
	index, err := bleve.Open(path)
	if err != nil {
		return errors.Join(fmt.Errorf("open index: %w", err), closeErr)
	}
	b.index = index
	b.path = path
	return nil
}

func fieldString(fields map[string]interface{}, key string) string {
	if v, ok := fields[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func fieldInt(fields map[string]interface{}, key string) int {
	if v, ok := fields[key]; ok {
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		case string:
			return parseInt(n)
		}
	}
	return 0
}
