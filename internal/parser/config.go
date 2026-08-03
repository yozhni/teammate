package parser

const (
	// DefaultMaxFileSize is the maximum file size the parser will process.
	DefaultMaxFileSize = 50 * 1024 * 1024 // 50MB
	// DefaultMaxCacheEntries is the maximum number of cached parse results.
	DefaultMaxCacheEntries = 1000
)

// Config holds configuration parameters for the parser and cache.
type Config struct {
	MaxFileSize     int
	MaxCacheEntries int
}

// DefaultConfig returns a Config with default values for max file size and cache entries.
func DefaultConfig() *Config {
	return &Config{
		MaxFileSize:     DefaultMaxFileSize,
		MaxCacheEntries: DefaultMaxCacheEntries,
	}
}
