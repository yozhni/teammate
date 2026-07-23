package docs

// DocChunk is the output of any DataCollector.
// Compatible with existing vector/BM25 metadata contract.
type DocChunk struct {
	Source    string            // file path relative to root
	ChunkType string            // "doc_markdown", "doc_diagram", "doc_api", etc.
	Name      string            // section/endpoint/table/package name
	Content   string            // extracted text for embedding
	LineStart int               // 1-indexed line number in source file
	LineEnd   int
	Metadata  map[string]string // extra key-value pairs
}
