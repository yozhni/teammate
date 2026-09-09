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

func TestCollectDockerfile_Stages(t *testing.T) {
	c := &DockerfileCollector{}
	lines := []string{
		"FROM golang:1.21 AS builder",
		"RUN go build -o /bin/app .",
		"EXPOSE 8080",
		"FROM alpine:3.19",
	}

	chunks := c.collectDockerfile("Dockerfile", lines)

	if len(chunks) != 4 {
		t.Fatalf("expected 4 chunks, got %d", len(chunks))
	}
	if chunks[0].Metadata["config_type"] != "docker_stage" {
		t.Errorf("chunks[0] config_type = %q, want docker_stage", chunks[0].Metadata["config_type"])
	}
	if chunks[0].Name != "builder (from golang:1.21)" {
		t.Errorf("chunks[0] Name = %q, want %q", chunks[0].Name, "builder (from golang:1.21)")
	}
	if chunks[1].Metadata["config_type"] != "docker_command" {
		t.Errorf("chunks[1] config_type = %q, want docker_command", chunks[1].Metadata["config_type"])
	}
	if chunks[2].Metadata["config_type"] != "docker_port" {
		t.Errorf("chunks[2] config_type = %q, want docker_port", chunks[2].Metadata["config_type"])
	}
	if chunks[3].Name != "alpine:3.19" {
		t.Errorf("chunks[3] Name = %q, want %q", chunks[3].Name, "alpine:3.19")
	}
}

func TestCollectDockerfileNoAlias(t *testing.T) {
	c := &DockerfileCollector{}
	lines := []string{
		"FROM node:20",
		"RUN npm install",
	}

	chunks := c.collectDockerfile("Dockerfile", lines)

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}
	if chunks[0].Name != "node:20" {
		t.Errorf("chunks[0] Name = %q, want %q", chunks[0].Name, "node:20")
	}
	if chunks[1].Content != "npm install" {
		t.Errorf("chunks[1] Content = %q, want %q", chunks[1].Content, "npm install")
	}
}

func TestCollectJenkinsfile_Stages(t *testing.T) {
	c := &DockerfileCollector{}
	lines := []string{
		"pipeline {",
		"    stages {",
		"        stage('Build') {",
		"            steps { sh 'go build' }",
		"        }",
		"        stage('Test') {",
		"            steps { sh 'go test' }",
		"        }",
		"    }",
		"}",
	}

	chunks := c.collectJenkinsfile("Jenkinsfile", lines)

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}
	if chunks[0].Metadata["config_type"] != "ci_stage" {
		t.Errorf("chunks[0] config_type = %q, want ci_stage", chunks[0].Metadata["config_type"])
	}
	if chunks[0].Name != "Build" {
		t.Errorf("chunks[0] Name = %q, want %q", chunks[0].Name, "Build")
	}
	if chunks[1].Name != "Test" {
		t.Errorf("chunks[1] Name = %q, want %q", chunks[1].Name, "Test")
	}
}

func TestCollectCompose_Services(t *testing.T) {
	c := &DockerfileCollector{}
	input := []byte(`version: "3.8"
services:
  api:
    image: nginx:latest
    ports:
      - "8080:80"
    environment:
      - NODE_ENV=production
  web:
    image: node:20
`)
	chunks, err := c.Collect("docker-compose.yml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}
	if chunks[0].Metadata["config_type"] != "compose_service" {
		t.Errorf("chunks[0] config_type = %q, want compose_service", chunks[0].Metadata["config_type"])
	}
	if chunks[0].Name != "api" {
		t.Errorf("chunks[0] Name = %q, want api", chunks[0].Name)
	}
	if chunks[0].Metadata["image"] != "nginx:latest" {
		t.Errorf("chunks[0] image = %q, want nginx:latest", chunks[0].Metadata["image"])
	}
	if chunks[0].Metadata["ports"] != "8080:80" {
		t.Errorf("chunks[0] ports = %q, want 8080:80", chunks[0].Metadata["ports"])
	}
	if chunks[0].Metadata["environment"] != "NODE_ENV=production" {
		t.Errorf("chunks[0] environment = %q, want NODE_ENV=production", chunks[0].Metadata["environment"])
	}
	if chunks[1].Name != "web" {
		t.Errorf("chunks[1] Name = %q, want web", chunks[1].Name)
	}
	if chunks[1].Metadata["image"] != "node:20" {
		t.Errorf("chunks[1] image = %q, want node:20", chunks[1].Metadata["image"])
	}
}

func TestCollectCompose_EmptyServices(t *testing.T) {
	c := &DockerfileCollector{}
	input := []byte(`version: "3.8"
services: {}
`)
	chunks, err := c.Collect("docker-compose.yml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(chunks))
	}
}

func TestCollectCompose_NoServices(t *testing.T) {
	c := &DockerfileCollector{}
	input := []byte(`version: "3.8"
networks:
  default:
    driver: bridge
`)
	chunks, err := c.Collect("docker-compose.yml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks for no services, got %d", len(chunks))
	}
}

func TestCollectCompose_ComposeYamlFilename(t *testing.T) {
	c := &DockerfileCollector{}
	input := []byte("services:\n  db:\n    image: postgres:16\n")
	chunks, err := c.Collect("compose.yaml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}
	if chunks[0].Name != "db" {
		t.Errorf("Name = %q, want db", chunks[0].Name)
	}
}

func TestCollectGitlabCI(t *testing.T) {
	c := &DockerfileCollector{}
	input := []byte(`stages:
  - build
  - test

build:
  stage: build
  script:
    - go build
test:
  stage: test
  script:
    - go test
`)
	chunks, err := c.Collect(".gitlab-ci.yml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	jobCount := 0
	for _, chunk := range chunks {
		if chunk.Metadata["config_type"] == "ci_job" {
			jobCount++
		}
	}
	if jobCount != 2 {
		t.Errorf("expected 2 ci_job chunks, got %d", jobCount)
	}
}

func TestCollectCircleCI(t *testing.T) {
	c := &DockerfileCollector{}
	input := []byte("version: 2.1\njobs:\n  build:\n    steps:\n      - run: go build\n")
	chunks, err := c.Collect(".circleci/config.yml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	jobCount := 0
	for _, chunk := range chunks {
		if chunk.Metadata["config_type"] == "ci_job" {
			jobCount++
		}
	}
	if jobCount != 1 {
		t.Errorf("expected 1 ci_job chunk, got %d", jobCount)
	}
}

func TestComposeNotDoubleCollectedAsCI(t *testing.T) {
	c := &DockerfileCollector{}
	input := []byte("services:\n  api:\n    image: nginx\n")
	chunks, err := c.Collect("docker-compose.yml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	for _, chunk := range chunks {
		if chunk.Metadata["config_type"] == "ci_job" || chunk.Metadata["config_type"] == "ci_step" {
			t.Errorf("compose file should not produce CI chunks, got %q", chunk.Metadata["config_type"])
		}
	}
}
