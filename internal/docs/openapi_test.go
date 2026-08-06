package docs

import (
	"testing"
)

func TestExtractJSONEndpoints_MultipleMethods(t *testing.T) {
	c := &OpenAPICollector{}
	doc := map[string]interface{}{
		"paths": map[string]interface{}{
			"/api": map[string]interface{}{
				"get":    map[string]interface{}{},
				"post":   map[string]interface{}{},
				"delete": map[string]interface{}{},
			},
		},
	}

	chunks := c.extractJSONEndpoints("test.json", doc)

	if len(chunks) != 3 {
		t.Fatalf("expected 3 chunks, got %d", len(chunks))
	}

	methods := make(map[string]bool)
	for _, chunk := range chunks {
		methods[chunk.Metadata["method"]] = true
	}

	if !methods["GET"] {
		t.Error("expected GET method")
	}
	if !methods["POST"] {
		t.Error("expected POST method")
	}
	if !methods["DELETE"] {
		t.Error("expected DELETE method")
	}
}

func TestExtractJSONEndpoints_SkipsNonHTTP(t *testing.T) {
	c := &OpenAPICollector{}
	doc := map[string]interface{}{
		"paths": map[string]interface{}{
			"/api": map[string]interface{}{
				"get":        map[string]interface{}{},
				"parameters": map[string]interface{}{},
			},
		},
	}

	chunks := c.extractJSONEndpoints("test.json", doc)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Metadata["method"] != "GET" {
		t.Errorf("expected method 'GET', got %q", chunks[0].Metadata["method"])
	}
}

func TestExtractJSONEndpoints_NoPaths(t *testing.T) {
	c := &OpenAPICollector{}
	doc := map[string]interface{}{}

	chunks := c.extractJSONEndpoints("test.json", doc)

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(chunks))
	}
}

func TestExtractJSONSchemas_Components(t *testing.T) {
	c := &OpenAPICollector{}
	doc := map[string]interface{}{
		"components": map[string]interface{}{
			"schemas": map[string]interface{}{
				"User":  map[string]interface{}{},
				"Order": map[string]interface{}{},
			},
		},
	}

	chunks := c.extractJSONSchemas("test.json", doc)

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}

	names := make(map[string]bool)
	for _, chunk := range chunks {
		names[chunk.Name] = true
	}

	if !names["User"] {
		t.Error("expected User schema")
	}
	if !names["Order"] {
		t.Error("expected Order schema")
	}
}

func TestExtractJSONSchemas_Definitions(t *testing.T) {
	c := &OpenAPICollector{}
	doc := map[string]interface{}{
		"definitions": map[string]interface{}{
			"schemas": map[string]interface{}{
				"Pet": map[string]interface{}{},
			},
		},
	}

	chunks := c.extractJSONSchemas("test.json", doc)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "Pet" {
		t.Errorf("expected name 'Pet', got %q", chunks[0].Name)
	}
}

func TestExtractJSONSchemas_Neither(t *testing.T) {
	c := &OpenAPICollector{}
	doc := map[string]interface{}{}

	chunks := c.extractJSONSchemas("test.json", doc)

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(chunks))
	}
}

func TestCollectOpenAPIJSON_Full(t *testing.T) {
	c := &OpenAPICollector{}
	content := []byte(`{
		"paths": {
			"/users": {
				"get": {},
				"post": {}
			}
		},
		"components": {
			"schemas": {
				"User": {}
			}
		}
	}`)

	chunks, err := c.Collect("openapi.json", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 3 {
		t.Fatalf("expected 3 chunks, got %d", len(chunks))
	}
}

func TestCollectOpenAPIJSON_EndpointsOnly(t *testing.T) {
	c := &OpenAPICollector{}
	content := []byte(`{
		"paths": {
			"/items": {
				"get": {}
			}
		}
	}`)

	chunks, err := c.Collect("openapi.json", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}
}

func TestCollectOpenAPIJSON_InvalidJSON(t *testing.T) {
	c := &OpenAPICollector{}
	content := []byte(`{invalid json`)

	chunks, err := c.Collect("openapi.json", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks for invalid JSON, got %d", len(chunks))
	}
}

func TestCollectGraphQL_SingleType(t *testing.T) {
	c := &OpenAPICollector{}
	content := []byte(`type User {
  id: ID!
  name: String
}
`)

	chunks, err := c.Collect("schema.graphql", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "User" {
		t.Errorf("expected name 'User', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["api_type"] != "graphql_type" {
		t.Errorf("expected api_type 'graphql_type', got %q", chunks[0].Metadata["api_type"])
	}
}

func TestCollectGraphQL_MultipleTypes(t *testing.T) {
	c := &OpenAPICollector{}
	content := []byte(`type User {
  id: ID!
}

type Post {
  id: ID!
  title: String
}
`)

	chunks, err := c.Collect("schema.graphql", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}

	names := make(map[string]bool)
	for _, chunk := range chunks {
		names[chunk.Name] = true
	}

	if !names["User"] {
		t.Error("expected User type")
	}
	if !names["Post"] {
		t.Error("expected Post type")
	}
}

func TestCollectGraphQL_CommentsSkipped(t *testing.T) {
	c := &OpenAPICollector{}
	content := []byte(`type User {
  # this is a comment
  id: ID!
}
`)

	chunks, err := c.Collect("schema.graphql", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	// Content should not contain the comment
	if len(chunks[0].Content) > 0 {
		for _, line := range splitLines(chunks[0].Content) {
			if len(line) > 0 && line[0] == '#' {
				t.Errorf("content should not contain comment: %q", line)
			}
		}
	}
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func TestParseGraphQLTypeBlock_Standard(t *testing.T) {
	c := &OpenAPICollector{}
	lines := []string{"type User {", "  id: ID!", "  name: String", "}"}

	endIdx, fields := c.parseGraphQLTypeBlock(lines, 1)

	if endIdx != 4 {
		t.Errorf("expected endIdx 4, got %d", endIdx)
	}
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
	if fields[0] != "id: ID!" {
		t.Errorf("expected 'id: ID!', got %q", fields[0])
	}
	if fields[1] != "name: String" {
		t.Errorf("expected 'name: String', got %q", fields[1])
	}
}

func TestParseGraphQLTypeBlock_EmptyBlock(t *testing.T) {
	c := &OpenAPICollector{}
	lines := []string{"type Empty {", "}"}

	endIdx, fields := c.parseGraphQLTypeBlock(lines, 1)

	if endIdx != 2 {
		t.Errorf("expected endIdx 2, got %d", endIdx)
	}
	if len(fields) != 0 {
		t.Errorf("expected 0 fields, got %d", len(fields))
	}
}

func TestParseGraphQLTypeBlock_WithComment(t *testing.T) {
	c := &OpenAPICollector{}
	lines := []string{"type User {", "  # internal", "  id: ID!", "}"}

	endIdx, fields := c.parseGraphQLTypeBlock(lines, 1)

	if endIdx != 4 {
		t.Errorf("expected endIdx 4, got %d", endIdx)
	}
	if len(fields) != 1 {
		t.Fatalf("expected 1 field, got %d", len(fields))
	}
	if fields[0] != "id: ID!" {
		t.Errorf("expected 'id: ID!', got %q", fields[0])
	}
}
