package parser

// Config holds configuration parameters for the parser and cache.
type Config struct {
	MaxFileSize     int
	MaxCacheEntries int
}

// DefaultConfig returns a Config matching config.yaml defaults.
func DefaultConfig() *Config {
	return &Config{
		MaxFileSize:     50 * 1024 * 1024,
		MaxCacheEntries: 1000,
	}
}
