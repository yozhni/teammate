package docs

import (
	"testing"
)

func TestCollectPackageJSON_AllFields(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`{"name":"myapp","version":"1.2.3","dependencies":{"react":"^18.0.0"},"devDependencies":{"jest":"^29.0.0"}}`)

	chunks, err := c.Collect("package.json", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 3 {
		t.Fatalf("expected 3 chunks, got %d", len(chunks))
	}

	// Check package chunk
	if chunks[0].Metadata["dep_type"] != "package" {
		t.Errorf("expected dep_type 'package', got %q", chunks[0].Metadata["dep_type"])
	}
	if chunks[0].Name != "myapp" {
		t.Errorf("expected name 'myapp', got %q", chunks[0].Name)
	}

	// Check dependency chunks
	depCount := 0
	devDepCount := 0
	for _, chunk := range chunks {
		if chunk.Metadata["dep_type"] == "npm_dep" {
			depCount++
		}
		if chunk.Metadata["dep_type"] == "npm_dev_dep" {
			devDepCount++
		}
	}
	if depCount != 1 {
		t.Errorf("expected 1 npm_dep, got %d", depCount)
	}
	if devDepCount != 1 {
		t.Errorf("expected 1 npm_dev_dep, got %d", devDepCount)
	}
}

func TestCollectPackageJSON_NoName(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`{"dependencies":{"lodash":"^4.17.0"}}`)

	chunks, err := c.Collect("package.json", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Metadata["dep_type"] != "npm_dep" {
		t.Errorf("expected dep_type 'npm_dep', got %q", chunks[0].Metadata["dep_type"])
	}
}

func TestCollectPackageJSON_InvalidJSON(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`this is not json`)

	chunks, err := c.Collect("package.json", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks for invalid JSON, got %d", len(chunks))
	}
}

func TestCollectPomXML_WithProjectAndDeps(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`<project>
  <groupId>com.example</groupId>
  <artifactId>myapp</artifactId>
  <version>1.0</version>
  <dependencies>
    <dependency>
      <groupId>org.springframework</groupId>
      <artifactId>spring-core</artifactId>
      <version>5.3.0</version>
    </dependency>
  </dependencies>
</project>`)

	chunks, err := c.Collect("pom.xml", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}

	// Check project chunk
	if chunks[0].Metadata["dep_type"] != "maven_project" {
		t.Errorf("expected dep_type 'maven_project', got %q", chunks[0].Metadata["dep_type"])
	}

	// Check dependency chunk
	if chunks[1].Metadata["dep_type"] != "maven_dep" {
		t.Errorf("expected dep_type 'maven_dep', got %q", chunks[1].Metadata["dep_type"])
	}
}

func TestCollectPomXML_ProjectOnly(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`<project>
  <groupId>org.lib</groupId>
  <artifactId>core</artifactId>
  <version>2.0</version>
</project>`)

	chunks, err := c.Collect("pom.xml", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Metadata["dep_type"] != "maven_project" {
		t.Errorf("expected dep_type 'maven_project', got %q", chunks[0].Metadata["dep_type"])
	}
}

func TestCollectPomXML_MissingGroupId(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`<project>
  <artifactId>orphan</artifactId>
  <version>1.0</version>
</project>`)

	chunks, err := c.Collect("pom.xml", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks for missing groupId, got %d", len(chunks))
	}
}

func TestCollectCargo_Full(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`[package]
name = "myapp"
version = "0.1.0"

[dependencies]
serde = "1.0"
tokio = { version = "1.0", features = ["full"] }
`)

	chunks, err := c.Collect("Cargo.toml", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) < 2 {
		t.Fatalf("expected at least 2 chunks, got %d", len(chunks))
	}

	// Check package chunk (appended last)
	lastChunk := chunks[len(chunks)-1]
	if lastChunk.Metadata["dep_type"] != "package" {
		t.Errorf("expected dep_type 'package', got %q", lastChunk.Metadata["dep_type"])
	}
	if lastChunk.Name != "myapp" {
		t.Errorf("expected name 'myapp', got %q", lastChunk.Name)
	}
}

func TestCollectCargo_PackageOnly(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`[package]
name = "lib"
version = "1.0"
`)

	chunks, err := c.Collect("Cargo.toml", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Metadata["dep_type"] != "package" {
		t.Errorf("expected dep_type 'package', got %q", chunks[0].Metadata["dep_type"])
	}
}

func TestCollectCargo_Empty(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(``)

	chunks, err := c.Collect("Cargo.toml", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks for empty file, got %d", len(chunks))
	}
}

func TestExtractMavenFields_Standard(t *testing.T) {
	block := `<groupId>com.example</groupId><artifactId>myapp</artifactId><version>1.0</version>`
	result := extractMavenFields(block)

	if result["groupId"] != "com.example" {
		t.Errorf("expected groupId 'com.example', got %q", result["groupId"])
	}
	if result["artifactId"] != "myapp" {
		t.Errorf("expected artifactId 'myapp', got %q", result["artifactId"])
	}
	if result["version"] != "1.0" {
		t.Errorf("expected version '1.0', got %q", result["version"])
	}
}

func TestExtractMavenFields_Empty(t *testing.T) {
	result := extractMavenFields("")

	if len(result) != 0 {
		t.Errorf("expected empty map, got %v", result)
	}
}

func TestExtractMavenFields_DuplicateTags(t *testing.T) {
	block := `<scope>test</scope><scope>compile</scope>`
	result := extractMavenFields(block)

	// Last value wins due to map assignment
	if result["scope"] != "compile" {
		t.Errorf("expected scope 'compile', got %q", result["scope"])
	}
}
