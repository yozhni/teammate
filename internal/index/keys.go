// Package index provides code indexing, search, and staleness detection.
package index

// Metadata key constants used across chunkembedder, project, bm25, and vectorstore.
// Changing these requires re-indexing existing projects.
const (
	KeyFilePath  = "file_path"
	KeyChunkType = "chunk_type"
	KeyChunkName = "chunk_name"
	KeyLineStart = "line_start"
	KeyLineEnd   = "line_end"
	KeySnippet   = "snippet"
)
