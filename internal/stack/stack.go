// Package stack detects a project's technology stack from its configuration
// files. Detection is pure and local: it reads manifests, environment files,
// and filenames — it never calls external services.
package stack

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/odvcencio/gotreesitter/grammars"
	"github.com/yozhni/teammate/internal/docs"
)

// defaultExcludeDirs are skipped during stack detection when no explicit list
// is provided.
var defaultExcludeDirs = []string{".git", "node_modules", "vendor", ".teammate", "testdata"}

// maxDetectFileSize caps the size of files read during stack detection.
// Files larger than this are skipped to avoid memory exhaustion.
const maxDetectFileSize = 50 << 20 // 50MB

// readCapped reads a file only if it is within maxDetectFileSize.
// The second return value reports whether the file was read.
func readCapped(path string) ([]byte, bool) {
	return readCappedWithLimit(path, maxDetectFileSize)
}

// readCappedWithLimit reads a file only if it is within limit bytes.
func readCappedWithLimit(path string, limit int64) ([]byte, bool) {
	info, err := os.Stat(path)
	if err != nil || info.Size() > limit {
		return nil, false
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return content, true
}

// Stack describes the detected technology stack of a project.
type Stack struct {
	Languages    []string          `json:"languages,omitempty"`
	Frameworks   []string          `json:"frameworks,omitempty"`
	Configs      []string          `json:"configs,omitempty"`
	Infra        []string          `json:"infra,omitempty"`
	Dependencies map[string]string `json:"dependencies,omitempty"`
	EnvVars      []string          `json:"env_vars,omitempty"`
	Summary      string            `json:"summary,omitempty"`
}

// Detect analyzes the project rooted at root and returns its detected stack.
// A nil excludeDirs uses defaultExcludeDirs; a non-nil (possibly empty) slice
// is used as-is, so passing []string{} disables exclusions.
func Detect(root string, excludeDirs []string) (*Stack, error) {
	if excludeDirs == nil {
		excludeDirs = defaultExcludeDirs
	}
	d := &detector{
		root:        root,
		excludeDirs: excludeDirs,
		languages:   make(map[string]bool),
		configs:     make(map[string]bool),
		infra:       make(map[string]bool),
		deps:        make(map[string]string),
		envVars:     make(map[string]bool),
	}
	if err := filepath.Walk(root, d.walk); err != nil {
		return nil, err
	}
	return d.build(), nil
}

// detector accumulates stack signals while walking a project tree.
type detector struct {
	root        string
	excludeDirs []string
	languages   map[string]bool
	configs     map[string]bool
	infra       map[string]bool
	deps        map[string]string
	envVars     map[string]bool
}

// walk is the filepath.WalkFn used by Detect.
func (d *detector) walk(path string, info os.FileInfo, err error) error {
	if err != nil || info == nil {
		return nil
	}
	if info.IsDir() {
		if path != d.root && d.isExcluded(path) {
			return filepath.SkipDir
		}
		return nil
	}
	if d.isExcluded(path) {
		return nil
	}

	base := filepath.Base(path)
	d.detectLanguage(path, base)
	d.detectInfra(path, base)

	switch {
	case isDepManifest(base):
		d.collectDeps(path, base)
	case isEnvFile(base):
		d.collectEnv(path, base)
	}
	return nil
}

// isExcluded reports whether path lies within an excluded directory.
func (d *detector) isExcluded(path string) bool {
	rel, err := filepath.Rel(d.root, path)
	if err != nil {
		rel = path
	}
	rel = filepath.ToSlash(rel)
	for _, ex := range d.excludeDirs {
		if rel == ex || strings.HasPrefix(rel, ex+"/") || strings.Contains(rel, "/"+ex+"/") {
			return true
		}
	}
	return false
}

// detectLanguage records the language of a source file. Config, data, and
// infrastructure files are skipped so they don't appear as "languages".
func (d *detector) detectLanguage(path, base string) {
	if isNonCodeFile(base, filepath.Ext(path)) {
		return
	}
	entry := grammars.DetectLanguage(path)
	if entry == nil || entry.Name == "" {
		return
	}
	d.languages[displayLanguage(entry.Name)] = true
}

// nonCodeExtensions are data/config/infra extensions excluded from language
// detection.
var nonCodeExtensions = map[string]bool{
	".json": true, ".yaml": true, ".yml": true, ".toml": true, ".ini": true,
	".md": true, ".markdown": true, ".txt": true, ".lock": true, ".mod": true,
	".sum": true, ".env": true, ".xml": true, ".tf": true, ".hcl": true,
	".prisma": true,
}

// nonCodeFiles are config/infra filenames excluded from language detection.
var nonCodeFiles = map[string]bool{
	"Dockerfile": true, "Makefile": true, "makefile": true,
	"Jenkinsfile": true, "Justfile": true, "justfile": true, "Gemfile": true,
}

// isNonCodeFile reports whether a file should be excluded from language detection.
func isNonCodeFile(base, ext string) bool {
	return nonCodeFiles[base] || nonCodeExtensions[ext]
}

// detectInfra records infrastructure signals from filenames and paths.
func (d *detector) detectInfra(path, base string) {
	lower := strings.ToLower(base)
	rel := strings.ToLower(filepath.ToSlash(path))

	switch {
	case base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile."):
		d.infra["docker"] = true
	case strings.Contains(lower, "docker-compose") || lower == "compose.yml" || lower == "compose.yaml":
		d.infra["docker-compose"] = true
	case strings.Contains(rel, ".github/workflows/"):
		d.infra["github-actions"] = true
	case lower == ".gitlab-ci.yml":
		d.infra["gitlab-ci"] = true
	case strings.Contains(rel, ".circleci/"):
		d.infra["circleci"] = true
	case base == "Jenkinsfile":
		d.infra["jenkins"] = true
	case strings.HasSuffix(lower, ".tf"):
		d.infra["terraform"] = true
	case lower == "makefile":
		d.infra["make"] = true
	case isKubernetesManifest(rel):
		d.infra["kubernetes"] = true
	}
}

// isKubernetesManifest reports whether a YAML file appears to live in a
// Kubernetes directory (used to avoid reading every YAML file).
func isKubernetesManifest(rel string) bool {
	if !strings.HasSuffix(rel, ".yaml") && !strings.HasSuffix(rel, ".yml") {
		return false
	}
	dir := filepath.ToSlash(filepath.Dir(rel))
	for _, part := range strings.Split(dir, "/") {
		switch part {
		case "k8s", "kubernetes", "manifests":
			return true
		}
	}
	return false
}

// depManifests is the set of top-level dependency manifests parsed for
// dependencies and framework detection. Lockfiles are intentionally excluded.
var depManifests = map[string]bool{
	"go.mod": true, "package.json": true, "pom.xml": true, "Cargo.toml": true,
	"requirements.txt": true, "pyproject.toml": true, "Gemfile": true, "build.gradle": true,
}

// isDepManifest reports whether base is a dependency manifest.
func isDepManifest(base string) bool { return depManifests[base] }

// envFileNames is the set of environment files whose variable names are captured.
var envFileNames = map[string]bool{
	".env": true, ".env.example": true, ".env.local": true,
	".env.dev": true, ".env.prod": true, ".env.test": true,
}

// isEnvFile reports whether base is an environment file.
func isEnvFile(base string) bool { return envFileNames[base] }

// collectDeps parses a dependency manifest and records its dependencies.
func (d *detector) collectDeps(path, base string) {
	content, ok := readCapped(path)
	if !ok {
		return
	}
	rel, err := filepath.Rel(d.root, path)
	if err != nil {
		rel = path
	}
	d.configs[base] = true

	chunks, err := (&docs.DependencyCollector{}).Collect(rel, content)
	if err != nil {
		return
	}
	for _, chunk := range chunks {
		if isProjectLevelChunk(chunk) {
			continue
		}
		if _, exists := d.deps[chunk.Name]; !exists {
			d.deps[chunk.Name] = chunk.Metadata["version"]
		}
	}
}

// isProjectLevelChunk reports whether a dependency chunk describes the project
// itself rather than an external dependency.
func isProjectLevelChunk(chunk docs.DocChunk) bool {
	switch chunk.Metadata["dep_type"] {
	case "package", "module", "maven_project", "python_package":
		return true
	}
	return false
}

// collectEnv parses an environment file and records its variable names.
func (d *detector) collectEnv(path, base string) {
	content, ok := readCapped(path)
	if !ok {
		return
	}
	rel, err := filepath.Rel(d.root, path)
	if err != nil {
		rel = path
	}
	d.configs[base] = true

	chunks, err := (&docs.EnvCollector{}).Collect(rel, content)
	if err != nil {
		return
	}
	for _, chunk := range chunks {
		d.envVars[chunk.Name] = true
	}
}

// build assembles the final Stack from collected signals.
func (d *detector) build() *Stack {
	s := &Stack{
		Languages:    sortedKeys(d.languages),
		Frameworks:   matchFrameworks(d.deps),
		Configs:      sortedKeys(d.configs),
		Infra:        sortedKeys(d.infra),
		Dependencies: d.deps,
		EnvVars:      sortedKeys(d.envVars),
	}
	s.Summary = buildSummary(s)
	return s
}

// buildSummary renders a compact one-line description of the stack.
func buildSummary(s *Stack) string {
	var parts []string
	if len(s.Languages) > 0 {
		parts = append(parts, "Languages: "+strings.Join(s.Languages, ", "))
	}
	if len(s.Frameworks) > 0 {
		parts = append(parts, "Frameworks: "+strings.Join(s.Frameworks, ", "))
	}
	if len(s.Infra) > 0 {
		parts = append(parts, "Infrastructure: "+strings.Join(s.Infra, ", "))
	}
	if len(s.Configs) > 0 {
		parts = append(parts, "Config files: "+strings.Join(s.Configs, ", "))
	}
	if len(s.EnvVars) > 0 {
		parts = append(parts, fmt.Sprintf("%d env vars", len(s.EnvVars)))
	}
	return strings.Join(parts, " | ")
}

// languageDisplay maps gotreesitter language names to display names.
var languageDisplay = map[string]string{
	"go": "Go", "javascript": "JavaScript", "typescript": "TypeScript",
	"python": "Python", "rust": "Rust", "java": "Java", "kotlin": "Kotlin",
	"ruby": "Ruby", "php": "PHP", "c_sharp": "C#", "cpp": "C++", "c": "C",
	"swift": "Swift", "dart": "Dart", "scala": "Scala", "elixir": "Elixir",
	"html": "HTML", "css": "CSS", "sql": "SQL", "bash": "Shell",
}

// displayLanguage returns a human-readable name for a gotreesitter language.
func displayLanguage(name string) string {
	if display, ok := languageDisplay[name]; ok {
		return display
	}
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}
