package parser

const (
	DefaultIncrementalThreshold = 10 * 1024 // 10KB
)

type Config struct {
	IncrementalThreshold int
}

func DefaultConfig() *Config {
	return &Config{
		IncrementalThreshold: DefaultIncrementalThreshold,
	}
}
