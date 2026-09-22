package stack

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func mustDetect(t *testing.T, dir string, excludeDirs []string) *Stack {
	t.Helper()
	s, err := Detect(dir, excludeDirs)
	if err != nil {
		t.Fatalf("Detect() error: %v", err)
	}
	return s
}

func TestDetect_GoProject(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example\n\ngo 1.26\n\nrequire github.com/gin-gonic/gin v1.9.0\n")
	writeFile(t, dir, "main.go", "package main\n")
	writeFile(t, dir, "Dockerfile", "FROM golang:1.26\n")

	s := mustDetect(t, dir, nil)

	if !contains(s.Languages, "Go") {
		t.Errorf("languages = %v, want Go", s.Languages)
	}
	if len(s.Languages) != 1 {
		t.Errorf("languages = %v, want only [Go] (config files must not count)", s.Languages)
	}
	if !contains(s.Frameworks, "gin") {
		t.Errorf("frameworks = %v, want gin", s.Frameworks)
	}
	if !contains(s.Infra, "docker") {
		t.Errorf("infra = %v, want docker", s.Infra)
	}
	if !contains(s.Configs, "go.mod") {
		t.Errorf("configs = %v, want go.mod", s.Configs)
	}
	if s.Dependencies["github.com/gin-gonic/gin"] != "v1.9.0" {
		t.Errorf("dependency version = %q, want v1.9.0", s.Dependencies["github.com/gin-gonic/gin"])
	}
	if s.Summary == "" {
		t.Error("summary is empty")
	}
}

func TestDetect_JSProject(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "package.json", `{"name":"web","dependencies":{"react":"^18.0.0","next":"^13.0.0"}}`)
	writeFile(t, dir, "index.ts", "export const x = 1\n")
	writeFile(t, dir, ".github/workflows/ci.yml", "jobs:\n  build:\n    steps: []\n")

	s := mustDetect(t, dir, nil)

	if !contains(s.Languages, "TypeScript") {
		t.Errorf("languages = %v, want TypeScript", s.Languages)
	}
	for _, want := range []string{"react", "next.js"} {
		if !contains(s.Frameworks, want) {
			t.Errorf("frameworks = %v, want %s", s.Frameworks, want)
		}
	}
	if !contains(s.Infra, "github-actions") {
		t.Errorf("infra = %v, want github-actions", s.Infra)
	}
}

func TestDetect_PythonProject(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "requirements.txt", "django>=4.2\ncelery==5.3.0\n")
	writeFile(t, dir, "app.py", "print('hi')\n")
	writeFile(t, dir, ".env.example", "DJANGO_SECRET=changeme\nDATABASE_URL=postgres://localhost\n")

	s := mustDetect(t, dir, nil)

	if !contains(s.Languages, "Python") {
		t.Errorf("languages = %v, want Python", s.Languages)
	}
	for _, want := range []string{"django", "celery"} {
		if !contains(s.Frameworks, want) {
			t.Errorf("frameworks = %v, want %s", s.Frameworks, want)
		}
	}
	if len(s.EnvVars) != 2 {
		t.Errorf("env vars = %v, want 2", s.EnvVars)
	}
	// Values must not be captured.
	for _, v := range s.EnvVars {
		if v == "changeme" || v == "postgres://localhost" {
			t.Errorf("env value leaked into keys: %v", s.EnvVars)
		}
	}
}

func TestDetect_InfraOnly(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "Dockerfile", "FROM alpine\n")
	writeFile(t, dir, "docker-compose.yml", "services:\n  db:\n    image: postgres:16\n")
	writeFile(t, dir, "main.tf", "resource \"aws_instance\" \"web\" {}\n")
	writeFile(t, dir, "k8s/deployment.yaml", "apiVersion: apps/v1\nkind: Deployment\n")

	s := mustDetect(t, dir, nil)

	for _, want := range []string{"docker", "docker-compose", "terraform", "kubernetes"} {
		if !contains(s.Infra, want) {
			t.Errorf("infra = %v, want %s", s.Infra, want)
		}
	}
}

func TestDetect_EmptyProject(t *testing.T) {
	dir := t.TempDir()
	s := mustDetect(t, dir, nil)

	if len(s.Languages) != 0 || len(s.Frameworks) != 0 || len(s.Infra) != 0 {
		t.Errorf("expected empty stack, got %+v", s)
	}
	if s.Summary != "" {
		t.Errorf("summary = %q, want empty", s.Summary)
	}
}

func TestDetect_ExcludesDirectories(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "main.go", "package main\n")
	writeFile(t, dir, "node_modules/pkg/index.js", "module.exports = {}\n")

	// node_modules is excluded by default.
	s := mustDetect(t, dir, nil)
	if contains(s.Languages, "JavaScript") {
		t.Errorf("languages = %v, should not include JavaScript from node_modules", s.Languages)
	}

	// With no exclusions, node_modules is walked.
	s = mustDetect(t, dir, []string{})
	if !contains(s.Languages, "JavaScript") {
		t.Errorf("languages = %v, want JavaScript when node_modules not excluded", s.Languages)
	}
}

func TestReadCapped_RejectsLargeFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "big.txt", "this content is longer than the limit")

	if _, ok := readCappedWithLimit(filepath.Join(dir, "big.txt"), 5); ok {
		t.Error("readCappedWithLimit should reject a file larger than the limit")
	}
	if _, ok := readCappedWithLimit(filepath.Join(dir, "big.txt"), 1024); !ok {
		t.Error("readCappedWithLimit should accept a file within the limit")
	}
	if _, ok := readCappedWithLimit(filepath.Join(dir, "missing.txt"), 1024); ok {
		t.Error("readCappedWithLimit should reject a missing file")
	}
}
