package docs

import (
	"encoding/json"
	"net/http"
	"strings"

	"gopkg.in/yaml.v3"
)

func init() {
	Register(&OpenAPICollector{})
}

// OpenAPICollector extracts endpoints, schemas, and types from
// OpenAPI/Swagger and GraphQL schema files.
type OpenAPICollector struct{}

// Name returns the collector identifier for OpenAPI files.
func (c *OpenAPICollector) Name() string { return "openapi" }

// Extensions returns the file extensions handled by the OpenAPI collector.
func (c *OpenAPICollector) Extensions() []string {
	return []string{".yaml", ".yml", ".json", ".graphql", ".gql"}
}

// Collect extracts API endpoints and schemas from OpenAPI and GraphQL files.
func (c *OpenAPICollector) Collect(path string, content []byte) ([]DocChunk, error) {
	base := strings.ToLower(strings.TrimSuffix(path, getExt(path)))
	ext := strings.ToLower(strings.TrimPrefix(getExt(path), "."))

	switch {
	case strings.Contains(base, "openapi") || strings.Contains(base, "swagger"):
		return c.collectOpenAPIYAML(path, content)
	case ext == "json" && strings.Contains(string(content), "openapi"):
		return c.collectOpenAPIJSON(path, content)
	case ext == "graphql" || ext == "gql":
		return c.collectGraphQL(path, content)
	}

	return nil, nil
}

func (c *OpenAPICollector) collectOpenAPIYAML(path string, content []byte) ([]DocChunk, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, nil
	}

	var chunks []DocChunk

	// Find the mapping node
	var root *yaml.Node
	for i := 0; i < len(doc.Content); i++ {
		if doc.Content[i].Kind == yaml.MappingNode {
			root = doc.Content[i]
			break
		}
	}
	if root == nil {
		return chunks, nil
	}

	// Walk top-level keys
	for i := 0; i < len(root.Content)-1; i += 2 {
		key := root.Content[i].Value
		value := root.Content[i+1]

		if key == "paths" && value.Kind == yaml.MappingNode {
			chunks = append(chunks, c.extractYAMLPaths(path, value)...)
		}

		if key == "components" || key == "definitions" {
			if value.Kind == yaml.MappingNode {
				chunks = append(chunks, c.extractYAMLSchemas(path, value)...)
			}
		}
	}

	return chunks, nil
}

func (c *OpenAPICollector) extractYAMLPaths(path string, pathsNode *yaml.Node) []DocChunk {
	var chunks []DocChunk

	for i := 0; i < len(pathsNode.Content)-1; i += 2 {
		apiPath := pathsNode.Content[i].Value
		methodsNode := pathsNode.Content[i+1]

		if methodsNode.Kind != yaml.MappingNode {
			continue
		}

		for j := 0; j < len(methodsNode.Content)-1; j += 2 {
			method := strings.ToUpper(methodsNode.Content[j].Value)
			// Skip non-HTTP methods (parameters, summary, etc.)
			if !isHTTPMethod(method) {
				continue
			}

			startLine := methodsNode.Content[j].Line
			endLine := methodsNode.Content[j+1].Line

			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_api",
				Name:      method + " " + apiPath,
				Content:   method + " " + apiPath,
				LineStart: startLine,
				LineEnd:   endLine,
				Metadata: map[string]string{
					"api_type": "endpoint",
					"method":   method,
					"path":     apiPath,
				},
			})
		}
	}

	return chunks
}

func (c *OpenAPICollector) extractYAMLSchemas(path string, schemasNode *yaml.Node) []DocChunk {
	var chunks []DocChunk

	for i := 0; i < len(schemasNode.Content)-1; i += 2 {
		schemaName := schemasNode.Content[i].Value
		schemaNode := schemasNode.Content[i+1]

		startLine := schemaNode.Line
		endLine := startLine
		if len(schemaNode.Content) > 0 {
			endLine = schemaNode.Content[len(schemaNode.Content)-1].Line
		}

		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: "doc_api",
			Name:      schemaName,
			Content:   schemaName,
			LineStart: startLine,
			LineEnd:   endLine,
			Metadata: map[string]string{
				"api_type": "schema",
			},
		})
	}

	return chunks
}

func (c *OpenAPICollector) collectOpenAPIJSON(path string, content []byte) ([]DocChunk, error) {
	var doc map[string]interface{}
	if err := json.Unmarshal(content, &doc); err != nil {
		return nil, nil
	}

	chunks := make([]DocChunk, 0, 8)
	chunks = append(chunks, c.extractJSONEndpoints(path, doc)...)
	chunks = append(chunks, c.extractJSONSchemas(path, doc)...)

	return chunks, nil
}

func (c *OpenAPICollector) extractJSONEndpoints(path string, doc map[string]interface{}) []DocChunk {
	var chunks []DocChunk

	paths, ok := doc["paths"].(map[string]interface{})
	if !ok {
		return chunks
	}

	for apiPath, methods := range paths {
		methodMap, ok := methods.(map[string]interface{})
		if !ok {
			continue
		}
		for method := range methodMap {
			if !isHTTPMethod(strings.ToUpper(method)) {
				continue
			}
			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_api",
				Name:      strings.ToUpper(method) + " " + apiPath,
				Content:   strings.ToUpper(method) + " " + apiPath,
				LineStart: 0,
				LineEnd:   0,
				Metadata: map[string]string{
					"api_type": "endpoint",
					"method":   strings.ToUpper(method),
					"path":     apiPath,
				},
			})
		}
	}

	return chunks
}

func (c *OpenAPICollector) extractJSONSchemas(path string, doc map[string]interface{}) []DocChunk {
	var chunks []DocChunk

	for _, schemasKey := range []string{"components", "definitions"} {
		schemas, ok := doc[schemasKey].(map[string]interface{})
		if !ok {
			continue
		}
		props, ok := schemas["schemas"].(map[string]interface{})
		if !ok {
			continue
		}
		for schemaName := range props {
			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_api",
				Name:      schemaName,
				Content:   schemaName,
				LineStart: 0,
				LineEnd:   0,
				Metadata: map[string]string{
					"api_type": "schema",
				},
			})
		}
	}

	return chunks
}

func (c *OpenAPICollector) collectGraphQL(path string, content []byte) ([]DocChunk, error) {
	var chunks []DocChunk
	lines := strings.Split(string(content), "\n")

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "type ") && strings.HasSuffix(trimmed, "{") {
			typeName := strings.TrimSuffix(strings.TrimPrefix(trimmed, "type "), " {")
			endLine, fields := c.parseGraphQLTypeBlock(lines, i+1)

			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_api",
				Name:      typeName,
				Content:   strings.Join(fields, "\n"),
				LineStart: i + 1,
				LineEnd:   endLine,
				Metadata: map[string]string{
					"api_type": "graphql_type",
				},
			})
		}
	}

	return chunks, nil
}

func (c *OpenAPICollector) parseGraphQLTypeBlock(lines []string, startIdx int) (int, []string) {
	endLine := startIdx + 1
	var fields []string

	for j := startIdx; j < len(lines); j++ {
		if strings.TrimSpace(lines[j]) == "}" {
			endLine = j + 1
			break
		}
		fieldLine := strings.TrimSpace(lines[j])
		if fieldLine != "" && !strings.HasPrefix(fieldLine, "#") {
			fields = append(fields, fieldLine)
		}
	}

	return endLine, fields
}

func isHTTPMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodHead, http.MethodOptions:
		return true
	}
	return false
}
