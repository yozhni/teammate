package docs

import (
	"testing"
)

func TestCollectCIWorkflow_JobAndSteps(t *testing.T) {
	c := &DockerfileCollector{}
	lines := []string{
		"jobs:",
		"  build:",
		"    - name: Checkout",
		"      uses: actions/checkout@v4",
		"    - Run tests",
	}

	chunks := c.collectCIWorkflow(".github/workflows/test.yml", lines)

	if len(chunks) < 2 {
		t.Fatalf("expected at least 2 chunks, got %d", len(chunks))
	}

	// Check for job chunk
	jobFound := false
	for _, chunk := range chunks {
		if chunk.Metadata["config_type"] == "ci_job" {
			jobFound = true
			if chunk.Name != "build" {
				t.Errorf("expected job name 'build', got %q", chunk.Name)
			}
		}
	}
	if !jobFound {
		t.Error("expected ci_job chunk")
	}
}

func TestCollectCIWorkflow_MultipleJobs(t *testing.T) {
	c := &DockerfileCollector{}
	lines := []string{
		"jobs:",
		"  build:",
		"    - Build",
		"  test:",
		"    - Test",
	}

	chunks := c.collectCIWorkflow(".github/workflows/test.yml", lines)

	jobCount := 0
	for _, chunk := range chunks {
		if chunk.Metadata["config_type"] == "ci_job" {
			jobCount++
		}
	}

	if jobCount != 2 {
		t.Errorf("expected 2 jobs, got %d", jobCount)
	}
}

func TestCollectCIWorkflow_NoSteps(t *testing.T) {
	c := &DockerfileCollector{}
	lines := []string{
		"jobs:",
		"  deploy:",
	}

	chunks := c.collectCIWorkflow(".github/workflows/test.yml", lines)

	jobCount := 0
	for _, chunk := range chunks {
		if chunk.Metadata["config_type"] == "ci_job" {
			jobCount++
		}
	}

	if jobCount != 1 {
		t.Errorf("expected 1 job, got %d", jobCount)
	}
}

func TestCollectMakefile_WithDeps(t *testing.T) {
	c := &DockerfileCollector{}
	lines := []string{
		"build: dep1 dep2",
		"\tgo build",
	}

	chunks := c.collectMakefile("Makefile", lines)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "build" {
		t.Errorf("expected name 'build', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["config_type"] != "make_target" {
		t.Errorf("expected config_type 'make_target', got %q", chunks[0].Metadata["config_type"])
	}
}

func TestCollectMakefile_NoDeps(t *testing.T) {
	c := &DockerfileCollector{}
	lines := []string{
		"clean:",
		"\trm -rf dist",
	}

	chunks := c.collectMakefile("Makefile", lines)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "clean" {
		t.Errorf("expected name 'clean', got %q", chunks[0].Name)
	}
}

func TestCollectMakefile_SkipsDotTargets(t *testing.T) {
	c := &DockerfileCollector{}
	lines := []string{
		".PHONY: build",
		"build:",
		"test:",
	}

	chunks := c.collectMakefile("Makefile", lines)

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}

	names := make(map[string]bool)
	for _, chunk := range chunks {
		names[chunk.Name] = true
	}

	if !names["build"] {
		t.Error("expected build target")
	}
	if !names["test"] {
		t.Error("expected test target")
	}
	if names[".PHONY"] {
		t.Error("should not include .PHONY target")
	}
}
