package index

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/search/query"
)

type BM25Index interface {
	Add(ctx context.Context, id string, text string, metadoc map[string]string) error
	Query(ctx context.Context, queryStr string, topK int) ([]Result, error)
	Save(path string) (*BleveIndex, error)
	Load(path string) (*BleveIndex, error)
	Close() error
}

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

func CreateBleveIndex(path string) (*BleveIndex, error) {
	mapping := bleve.NewIndexMapping()
	mapping.DefaultAnalyzer = "en"

	var index bleve.Index
	var err error
	if _, statErr := os.Stat(path); statErr == nil {
		index, err = bleve.Open(path)
		if err != nil {
			// Corrupt or incompatible index — delete and recreate
			os.RemoveAll(path)
			if mkErr := os.MkdirAll(filepath.Dir(path), 0700); mkErr != nil {
				return nil, fmt.Errorf("create bm25 dir: %w", mkErr)
			}
			index, err = bleve.New(path, mapping)
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, fmt.Errorf("create bm25 dir: %w", err)
		}
		index, err = bleve.New(path, mapping)
	}
	if err != nil {
		return nil, fmt.Errorf("create bm25 index: %w", err)
	}
	return &BleveIndex{index: index, path: path}, nil
}

func (b *BleveIndex) Add(ctx context.Context, id string, text string, metadoc map[string]string) error {
	doc := map[string]interface{}{
		"text":       text,
		"file_path":  metadoc["file_path"],
		"chunk_type": metadoc["chunk_type"],
		"chunk_name": metadoc["chunk_name"],
		"line_start": metadoc["line_start"],
		"line_end":   metadoc["line_end"],
		"snippet":    metadoc["snippet"],
	}
	return b.index.Index(id, doc)
}

func (b *BleveIndex) Query(ctx context.Context, queryStr string, topK int) ([]Result, error) {
	expanded := expandQuery(queryStr)
	q := query.NewMatchQuery(expanded)
	search := bleve.NewSearchRequest(q)
	search.Size = topK
	search.Fields = []string{"file_path", "chunk_type", "chunk_name", "line_start", "line_end", "snippet"}

	res, err := b.index.Search(search)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	results := make([]Result, len(res.Hits))
	for i, hit := range res.Hits {
		results[i] = Result{
			ID:        hit.ID,
			Score:     hit.Score,
			FilePath:  fieldString(hit.Fields, "file_path"),
			ChunkType: fieldString(hit.Fields, "chunk_type"),
			ChunkName: fieldString(hit.Fields, "chunk_name"),
			LineStart: fieldInt(hit.Fields, "line_start"),
			LineEnd:   fieldInt(hit.Fields, "line_end"),
			Snippet:   fieldString(hit.Fields, "snippet"),
		}
	}
	return results, nil
}

func (b *BleveIndex) Save(path string) (*BleveIndex, error) {
	return b, nil
}

func (b *BleveIndex) Close() error {
	return b.index.Close()
}

func (b *BleveIndex) Load(path string) (*BleveIndex, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return b, nil
	}
	b.index.Close()
	index, err := bleve.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open index: %w", err)
	}
	b.index = index
	b.path = path
	return b, nil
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
