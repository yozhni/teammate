package docs

import (
	"regexp"
)

func init() {
	Register(&TerraformCollector{})
}

// TerraformCollector extracts resources, variables, and modules from
// Terraform (.tf) files. It uses a line-based approach since .tf files are
// flat key/value declarations, not a structured grammar.
type TerraformCollector struct{}

// Name returns the collector identifier for Terraform files.
func (c *TerraformCollector) Name() string { return "terraform" }

// Extensions returns the file extensions handled by the Terraform collector.
func (c *TerraformCollector) Extensions() []string { return []string{".tf"} }

var (
	tfResourceRegex = regexp.MustCompile(`^\s*resource\s+"([^"]+)"\s+"([^"]+)"`)
	tfVariableRegex = regexp.MustCompile(`^\s*variable\s+"([^"]+)"`)
	tfModuleRegex   = regexp.MustCompile(`^\s*module\s+"([^"]+)"`)
	tfProviderRegex = regexp.MustCompile(`^\s*provider\s+"([^"]+)"`)
)

// Collect extracts resources, variables, and modules from a Terraform file.
func (c *TerraformCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	return collectLineChunks(path, content, func(line string) bool {
		return line == "" || line[0] == '#'
	},
		LineRule{
			Name:      "tf-resource",
			Match:     tfResourceRegex,
			ChunkType: "doc_config",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				name := sub[1] + "." + sub[2]
				return DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      name,
					Content:   name,
					LineStart: line,
					LineEnd:   line,
					Metadata:  map[string]string{"config_type": "tf_resource"},
				}, true
			},
		},
		LineRule{
			Name:      "tf-variable",
			Match:     tfVariableRegex,
			ChunkType: "doc_config",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				return DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      sub[1],
					Content:   sub[1],
					LineStart: line,
					LineEnd:   line,
					Metadata:  map[string]string{"config_type": "tf_variable"},
				}, true
			},
		},
		LineRule{
			Name:      "tf-module",
			Match:     tfModuleRegex,
			ChunkType: "doc_config",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				return DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      sub[1],
					Content:   sub[1],
					LineStart: line,
					LineEnd:   line,
					Metadata:  map[string]string{"config_type": "tf_module"},
				}, true
			},
		},
		LineRule{
			Name:      "tf-provider",
			Match:     tfProviderRegex,
			ChunkType: "doc_config",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				return DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      sub[1],
					Content:   sub[1],
					LineStart: line,
					LineEnd:   line,
					Metadata:  map[string]string{"config_type": "tf_provider"},
				}, true
			},
		},
	), nil
}
