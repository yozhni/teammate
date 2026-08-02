package parser

const (
	// DefaultIncrementalThreshold is the minimum file size change to trigger a full re-parse.
	DefaultIncrementalThreshold = 10 * 1024 // 10KB
	// DefaultMaxFileSize is the maximum file size the parser will process.
	DefaultMaxFileSize = 50 * 1024 * 1024 // 50MB
	// DefaultMaxCacheEntries is the maximum number of cached parse results.
	DefaultMaxCacheEntries = 1000
)

// Config holds configuration parameters for the parser and cache.
type Config struct {
	IncrementalThreshold int
	MaxFileSize          int
	MaxCacheEntries      int
}

// DefaultConfig returns a Config with default values for incremental threshold, max file size, and cache entries.
func DefaultConfig() *Config {
	return &Config{
		IncrementalThreshold: DefaultIncrementalThreshold,
		MaxFileSize:          DefaultMaxFileSize,
		MaxCacheEntries:      DefaultMaxCacheEntries,
	}
}
