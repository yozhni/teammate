package docs

import (
	"os"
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

// Lockfile tests using testdata files

func TestCollectPackageLock_v3(t *testing.T) {
	c := &DependencyCollector{}
	content := loadTestData(t, "lockfiles/package-lock-v3.json")
	chunks, err := c.Collect("package-lock.json", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	// 2 dependency chunks + 1 edge chunk (minimatch -> brace-expansion)
	if len(chunks) != 3 {
		t.Fatalf("got %d chunks, want 3", len(chunks))
	}

	found := make(map[string]bool)
	for _, chunk := range chunks {
		found[chunk.Name+":"+chunk.Metadata["version"]] = true
	}
	if !found["brace-expansion:2.0.1"] {
		t.Error("missing brace-expansion@2.0.1")
	}
	if !found["minimatch:3.1.2"] {
		t.Error("missing minimatch@3.1.2")
	}

	// Check edge chunk
	edgeFound := false
	for _, chunk := range chunks {
		if chunk.ChunkType == chunkTypeDocDependencyEdge {
			edgeFound = true
			if chunk.Name != "minimatch->brace-expansion" {
				t.Errorf("edge Name = %q, want %q", chunk.Name, "minimatch->brace-expansion")
			}
			if chunk.Metadata["parent"] != "minimatch" {
				t.Errorf("edge parent = %q, want %q", chunk.Metadata["parent"], "minimatch")
			}
			if chunk.Metadata["child"] != "brace-expansion" {
				t.Errorf("edge child = %q, want %q", chunk.Metadata["child"], "brace-expansion")
			}
			if chunk.Metadata["child_version_range"] != "^2.0.1" {
				t.Errorf("edge child_version_range = %q, want %q", chunk.Metadata["child_version_range"], "^2.0.1")
			}
		}
	}
	if !edgeFound {
		t.Error("missing dependency edge chunk")
	}
}

func TestCollectPackageLock_TransitiveChain(t *testing.T) {
	c := &DependencyCollector{}
	content := loadTestData(t, "lockfiles/package-lock-chain.json")

	chunks, err := c.Collect("package-lock.json", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	// 4 dependency chunks (client-javascript, glob, minimatch, brace-expansion)
	// + 3 edge chunks (client-javascript->glob, glob->minimatch, minimatch->brace-expansion)
	if len(chunks) != 7 {
		t.Fatalf("got %d chunks, want 7", len(chunks))
	}

	found := make(map[string]bool)
	var edges []DocChunk
	for _, chunk := range chunks {
		if chunk.ChunkType == chunkTypeDocDependencyEdge {
			edges = append(edges, chunk)
			continue
		}
		found[chunk.Name+":"+chunk.Metadata["version"]] = true
	}

	for _, want := range []string{
		"@reportportal/client-javascript:5.1.0",
		"glob:8.1.0",
		"minimatch:5.0.1",
		"brace-expansion:2.0.1",
	} {
		if !found[want] {
			t.Errorf("missing dependency %s", want)
		}
	}

	if len(edges) != 3 {
		t.Fatalf("got %d edges, want 3", len(edges))
	}
	edgeNames := make(map[string]string)
	for _, e := range edges {
		edgeNames[e.Name] = e.Metadata["child_version_range"]
	}
	wantEdges := map[string]string{
		"@reportportal/client-javascript->glob": "^8.0.3",
		"glob->minimatch":                       "^5.0.1",
		"minimatch->brace-expansion":            "^2.0.1",
	}
	for name, wantRange := range wantEdges {
		gotRange, ok := edgeNames[name]
		if !ok {
			t.Errorf("missing edge %s", name)
			continue
		}
		if gotRange != wantRange {
			t.Errorf("edge %s child_version_range = %q, want %q", name, gotRange, wantRange)
		}
	}
}

func TestCollectPackageLock_v1(t *testing.T) {
	c := &DependencyCollector{}
	content := loadTestData(t, "lockfiles/package-lock-v1.json")

	chunks, err := c.Collect("package-lock.json", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	// 3 dependency chunks + 1 edge chunk (minimatch -> brace-expansion)
	if len(chunks) != 4 {
		t.Fatalf("got %d chunks, want 4", len(chunks))
	}

	found := make(map[string]bool)
	for _, chunk := range chunks {
		found[chunk.Name+":"+chunk.Metadata["version"]] = true
	}
	if !found["brace-expansion:1.1.11"] {
		t.Error("missing brace-expansion@1.1.11")
	}
	if !found["balanced-match:1.0.0"] {
		t.Error("missing balanced-match@1.0.0")
	}
	if !found["minimatch:3.1.2"] {
		t.Error("missing minimatch@3.1.2")
	}

	// Check edge chunk
	edgeFound := false
	for _, chunk := range chunks {
		if chunk.ChunkType == chunkTypeDocDependencyEdge {
			edgeFound = true
			if chunk.Name != "minimatch->brace-expansion" {
				t.Errorf("edge Name = %q, want %q", chunk.Name, "minimatch->brace-expansion")
			}
			if chunk.Metadata["parent"] != "minimatch" {
				t.Errorf("edge parent = %q, want %q", chunk.Metadata["parent"], "minimatch")
			}
			if chunk.Metadata["child"] != "brace-expansion" {
				t.Errorf("edge child = %q, want %q", chunk.Metadata["child"], "brace-expansion")
			}
			if chunk.Metadata["child_version_range"] != "^1.1.7" {
				t.Errorf("edge child_version_range = %q, want %q", chunk.Metadata["child_version_range"], "^1.1.7")
			}
		}
	}
	if !edgeFound {
		t.Error("missing dependency edge chunk")
	}
}

func TestCollectPackageLock_invalidJSON(t *testing.T) {
	c := &DependencyCollector{}
	chunks, err := c.Collect("package-lock.json", []byte("not json"))
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("got %d chunks, want 0 for invalid JSON", len(chunks))
	}
}

func TestCollectPackageLock_v3_edgeChunks(t *testing.T) {
	input := []byte(`{
  "lockfileVersion": 3,
  "packages": {
    "": {"name": "my-app", "version": "1.0.0"},
    "node_modules/lodash": {"version": "4.17.21"},
    "node_modules/express": {
      "version": "4.18.2",
      "dependencies": {
        "lodash": "^4.17.21",
        "accepts": "~1.3.8"
      }
    },
    "node_modules/accepts": {"version": "1.3.8"}
  }
}`)
	c := &DependencyCollector{}
	chunks, err := c.Collect("package-lock.json", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	// 3 dependency chunks + 2 edge chunks (express -> lodash, express -> accepts)
	if len(chunks) != 5 {
		t.Fatalf("got %d chunks, want 5", len(chunks))
	}

	edges := make(map[string]DocChunk)
	for _, chunk := range chunks {
		if chunk.ChunkType == chunkTypeDocDependencyEdge {
			edges[chunk.Name] = chunk
		}
	}

	if len(edges) != 2 {
		t.Fatalf("got %d edge chunks, want 2", len(edges))
	}

	edge1, ok := edges["express->lodash"]
	if !ok {
		t.Error("missing edge express->lodash")
	} else {
		if edge1.Metadata["parent_version"] != "4.18.2" {
			t.Errorf("edge parent_version = %q, want %q", edge1.Metadata["parent_version"], "4.18.2")
		}
		if edge1.Metadata["child_version_range"] != "^4.17.21" {
			t.Errorf("edge child_version_range = %q, want %q", edge1.Metadata["child_version_range"], "^4.17.21")
		}
	}

	edge2, ok := edges["express->accepts"]
	if !ok {
		t.Error("missing edge express->accepts")
	} else if edge2.Metadata["child_version_range"] != "~1.3.8" {
		t.Errorf("edge child_version_range = %q, want %q", edge2.Metadata["child_version_range"], "~1.3.8")
	}
}

func TestCollectPackageLock_v1_edgeChunks(t *testing.T) {
	input := []byte(`{
  "dependencies": {
    "lodash": {"version": "4.17.21"},
    "express": {
      "version": "4.18.2",
      "requires": {
        "lodash": "^4.17.21"
      }
    }
  }
}`)
	c := &DependencyCollector{}
	chunks, err := c.Collect("package-lock.json", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	// 2 dependency chunks + 1 edge chunk
	if len(chunks) != 3 {
		t.Fatalf("got %d chunks, want 3", len(chunks))
	}

	edgeFound := false
	for _, chunk := range chunks {
		if chunk.ChunkType == chunkTypeDocDependencyEdge {
			edgeFound = true
			if chunk.Name != "express->lodash" {
				t.Errorf("edge Name = %q, want %q", chunk.Name, "express->lodash")
			}
		}
	}
	if !edgeFound {
		t.Error("missing dependency edge chunk")
	}
}

func TestCollectYarnLock(t *testing.T) {
	c := &DependencyCollector{}
	content := loadTestData(t, "lockfiles/yarn.lock")

	chunks, err := c.Collect("yarn.lock", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}

	assertChunk(t, chunks[0], "brace-expansion", "2.0.1", "yarn_lock")
	assertChunk(t, chunks[1], "minimatch", "3.1.2", "yarn_lock")
}

func TestCollectYarnLock_dedup(t *testing.T) {
	input := []byte(`brace-expansion@^2.0.1:
  version "2.0.1"

brace-expansion@^2.0.0:
  version "2.0.1"
`)
	c := &DependencyCollector{}
	chunks, err := c.Collect("yarn.lock", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 1 {
		t.Errorf("got %d chunks, want 1 (dedup)", len(chunks))
	}
}

func TestCollectPnpmLock(t *testing.T) {
	c := &DependencyCollector{}
	content := loadTestData(t, "lockfiles/pnpm-lock.yaml")

	chunks, err := c.Collect("pnpm-lock.yaml", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}

	assertChunk(t, chunks[0], "brace-expansion", "2.0.1", "pnpm_lock")
	assertChunk(t, chunks[1], "minimatch", "3.1.2", "pnpm_lock")
}

func TestCollectPoetryLock(t *testing.T) {
	c := &DependencyCollector{}
	content := loadTestData(t, "lockfiles/poetry.lock")

	chunks, err := c.Collect("poetry.lock", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}

	assertChunk(t, chunks[0], "brace-expansion", "2.0.1", "poetry_lock")
	assertChunk(t, chunks[1], "minimatch", "3.1.2", "poetry_lock")
}

func TestCollectPipfileLock(t *testing.T) {
	c := &DependencyCollector{}
	content := loadTestData(t, "lockfiles/Pipfile.lock")

	chunks, err := c.Collect("Pipfile.lock", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}

	assertChunk(t, chunks[0], "brace-expansion", "==2.0.1", "pipenv_lock")
	assertChunk(t, chunks[1], "minimatch", "==3.1.2", "pipenv_lock")
}

func TestCollectRequirementsTxt(t *testing.T) {
	c := &DependencyCollector{}
	content := loadTestData(t, "lockfiles/requirements.txt")

	chunks, err := c.Collect("requirements.txt", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	if len(chunks) != 4 {
		t.Fatalf("got %d chunks, want 4", len(chunks))
	}

	assertChunk(t, chunks[0], "brace-expansion", ">= 2.0.1", "requirements")
	assertChunk(t, chunks[1], "minimatch", "== 3.1.2", "requirements")
	assertChunk(t, chunks[2], "requests", "~= 2.28.0", "requirements")
	assertChunk(t, chunks[3], "pytest", ">= 7.0", "requirements")
}

func TestCollectRequirementsTxt_skipComments(t *testing.T) {
	input := []byte(`# This is a comment
brace-expansion>=2.0.1
# Another comment
`)
	c := &DependencyCollector{}
	chunks, err := c.Collect("requirements.txt", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 1 {
		t.Errorf("got %d chunks, want 1", len(chunks))
	}
}

func TestCollectRequirementsTxt_indentedLines(t *testing.T) {
	// The original collector trimmed each line before matching. Leading
	// whitespace must not prevent a requirement from being captured.
	c := &DependencyCollector{}
	input := []byte("  requests>=2.0\n   django==4.2\n")
	chunks, err := c.Collect("requirements.txt", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	if chunks[0].Name != "requests" {
		t.Errorf("chunks[0].Name = %q, want requests", chunks[0].Name)
	}
	if chunks[1].Name != "django" {
		t.Errorf("chunks[1].Name = %q, want django", chunks[1].Name)
	}
}

func TestCollectNpmShrinkwrap(t *testing.T) {
	input := []byte(`{
  "packages": {
    "node_modules/lodash": {"version": "4.17.21"}
  }
}`)
	c := &DependencyCollector{}
	chunks, err := c.Collect("npm-shrinkwrap.json", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks, want 1", len(chunks))
	}
	assertChunk(t, chunks[0], "lodash", "4.17.21", "npm_lock")
}

func TestCollectUnknownDepFile(t *testing.T) {
	c := &DependencyCollector{}
	chunks, err := c.Collect("unknown.lock", []byte("content"))
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("got %d chunks, want 0 for unknown file", len(chunks))
	}
}

func TestCollectPyproject(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`[project]
name = "myapp"
version = "0.1.0"
dependencies = [
    "requests>=2.28",
    "fastapi>=0.100",
]

[project.optional-dependencies]
dev = [
    "pytest>=7.0",
]
`)
	chunks, err := c.Collect("pyproject.toml", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 4 {
		t.Fatalf("got %d chunks, want 4", len(chunks))
	}
	assertChunk(t, chunks[0], "requests", ">=2.28", "pyproject_dep")
	assertChunk(t, chunks[1], "fastapi", ">=0.100", "pyproject_dep")
	assertChunk(t, chunks[2], "pytest", ">=7.0", "pyproject_dep")
	if chunks[3].Metadata["dep_type"] != "python_package" {
		t.Errorf("chunks[3] dep_type = %q, want python_package", chunks[3].Metadata["dep_type"])
	}
	if chunks[3].Name != "myapp" {
		t.Errorf("chunks[3] Name = %q, want myapp", chunks[3].Name)
	}
}

func TestCollectPyproject_InlineArray(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`[project]
name = "app"
version = "1.0.0"
dependencies = ["requests", "click"]
`)
	chunks, err := c.Collect("pyproject.toml", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 3 {
		t.Fatalf("got %d chunks, want 3", len(chunks))
	}
	assertChunk(t, chunks[0], "requests", "", "pyproject_dep")
	assertChunk(t, chunks[1], "click", "", "pyproject_dep")
	if chunks[2].Metadata["dep_type"] != "python_package" {
		t.Errorf("chunks[2] dep_type = %q, want python_package", chunks[2].Metadata["dep_type"])
	}
}

func TestCollectPyproject_BuildSystemRequires(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`[build-system]
requires = ["setuptools>=61.0", "wheel"]
`)
	chunks, err := c.Collect("pyproject.toml", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	if chunks[0].Metadata["dep_type"] != "pyproject_build_dep" {
		t.Errorf("chunks[0] dep_type = %q, want pyproject_build_dep", chunks[0].Metadata["dep_type"])
	}
	assertChunk(t, chunks[0], "setuptools", ">=61.0", "pyproject_build_dep")
	assertChunk(t, chunks[1], "wheel", "", "pyproject_build_dep")
}

func TestCollectPyproject_Empty(t *testing.T) {
	c := &DependencyCollector{}
	chunks, err := c.Collect("pyproject.toml", []byte(""))
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("got %d chunks, want 0 for empty", len(chunks))
	}
}

func TestCollectGemfile(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`source "https://rubygems.org"

gem "rails", "~> 7.0"
gem "pg"
`)
	chunks, err := c.Collect("Gemfile", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	assertChunk(t, chunks[0], "rails", "~> 7.0", "gem")
	assertChunk(t, chunks[1], "pg", "", "gem")
}

func TestCollectGemfile_SkipsCommentsAndSource(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`# frozen_string_literal: true
source "https://rubygems.org"
gem "nokogiri"
`)
	chunks, err := c.Collect("Gemfile", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks, want 1", len(chunks))
	}
	assertChunk(t, chunks[0], "nokogiri", "", "gem")
}

func TestCollectGradle(t *testing.T) {
	c := &DependencyCollector{}
	content := []byte(`plugins {
    id 'java'
}

dependencies {
    implementation 'com.google.guava:guava:31.1-jre'
    api 'org.springframework:spring-core:5.3.0'
}
`)
	chunks, err := c.Collect("build.gradle", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	if chunks[0].Name != "com.google.guava:guava:31.1-jre" {
		t.Errorf("Name = %q, want %q", chunks[0].Name, "com.google.guava:guava:31.1-jre")
	}
	if chunks[0].Metadata["config_type"] != "implementation" {
		t.Errorf("config_type = %q, want %q", chunks[0].Metadata["config_type"], "implementation")
	}
	if chunks[0].Metadata["dep_type"] != "gradle_dep" {
		t.Errorf("dep_type = %q, want %q", chunks[0].Metadata["dep_type"], "gradle_dep")
	}
	if chunks[1].Name != "org.springframework:spring-core:5.3.0" {
		t.Errorf("Name = %q, want %q", chunks[1].Name, "org.springframework:spring-core:5.3.0")
	}
}

func TestCollectGradle_SkipsNonDependencyCoordinates(t *testing.T) {
	c := &DependencyCollector{}
	// Coordinates without a ":" (e.g. plugin ids) are not dependencies.
	content := []byte(`plugins {
    id 'java'
}`)
	chunks, err := c.Collect("build.gradle", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("got %d chunks, want 0 for non-dependency coordinates", len(chunks))
	}
}

// Helper functions

func loadTestData(t *testing.T, relPath string) []byte {
	t.Helper()
	content, err := os.ReadFile("../../tests/testdata/" + relPath)
	if err != nil {
		t.Fatalf("failed to read tests/testdata/%s: %v", relPath, err)
	}
	return content
}

func assertChunk(t *testing.T, chunk DocChunk, wantName, wantVersion, wantDepType string) {
	t.Helper()
	if chunk.Name != wantName {
		t.Errorf("Name = %q, want %q", chunk.Name, wantName)
	}
	if chunk.ChunkType != chunkTypeDocDependency {
		t.Errorf("ChunkType = %q, want %q", chunk.ChunkType, chunkTypeDocDependency)
	}
	if chunk.Metadata["version"] != wantVersion {
		t.Errorf("Metadata[version] = %q, want %q", chunk.Metadata["version"], wantVersion)
	}
	if chunk.Metadata["dep_type"] != wantDepType {
		t.Errorf("Metadata[dep_type] = %q, want %q", chunk.Metadata["dep_type"], wantDepType)
	}
}
