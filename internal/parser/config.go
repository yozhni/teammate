package parser

const (
	DefaultIncrementalThreshold = 10 * 1024         // 10KB
	DefaultMaxFileSize          = 50 * 1024 * 1024  // 50MB
	DefaultMaxCacheEntries      = 1000
)

type Config struct {
	IncrementalThreshold int
	MaxFileSize          int
	MaxCacheEntries      int
}

func DefaultConfig() *Config {
	return &Config{
		IncrementalThreshold: DefaultIncrementalThreshold,
		MaxFileSize:          DefaultMaxFileSize,
		MaxCacheEntries:      DefaultMaxCacheEntries,
	}
}
