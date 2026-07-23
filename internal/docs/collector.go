package docs

// DataCollector defines the interface for collecting documentation data
// from non-code files. Each collector handles specific file types and
// extracts structured chunks for indexing.
//
// To add a new collector:
//  1. Create a new file in internal/docs/
//  2. Implement the DataCollector interface
//  3. Call Register() in init()
//
// No other files need to be modified.
type DataCollector interface {
	// Name returns the collector's identifier (e.g., "markdown", "mermaid").
	Name() string

	// Extensions returns the file extensions this collector handles
	// (e.g., [".md"], [".mmd", ".puml"]).
	Extensions() []string

	// Collect processes a file and returns extracted chunks.
	// path is the file path relative to project root.
	// content is the raw file bytes.
	Collect(path string, content []byte) ([]DocChunk, error)
}
