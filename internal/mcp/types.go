package mcp

// SearchResult represents a single search result with file location, score, and snippet.
type SearchResult struct {
	FilePath  string  `json:"filePath"`
	LineStart int     `json:"lineStart"`
	LineEnd   int     `json:"lineEnd"`
	ChunkType string  `json:"chunkType"`
	ChunkName string  `json:"chunkName"`
	Score     float64 `json:"score"`
	Snippet   string  `json:"snippet"`
}
