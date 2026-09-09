package docs

import (
	"strings"
)

func init() {
	Register(&KubernetesCollector{})
}

// KubernetesCollector extracts resource metadata (kind, name, apiVersion)
// from Kubernetes YAML manifests. It shares the .yaml/.yml extensions with
// DockerfileCollector, so it only emits chunks when a `kind:` key is present.
type KubernetesCollector struct{}

// Name returns the collector identifier for Kubernetes manifests.
func (c *KubernetesCollector) Name() string { return "kubernetes" }

// Extensions returns the file extensions handled by the Kubernetes collector.
func (c *KubernetesCollector) Extensions() []string { return []string{".yaml", ".yml"} }

// Collect extracts resource metadata from a Kubernetes manifest.
// Returns nil chunks if the file is not a manifest (no `kind:` key), which
// prevents double-collection with the Dockerfile/CI collector.
func (c *KubernetesCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	if !strings.Contains(string(content), "kind:") {
		return nil, nil
	}
	s := &k8sScanner{path: path}
	for _, line := range strings.Split(string(content), "\n") {
		s.scan(line)
	}
	s.flush()
	return s.chunks, nil
}

// k8sScanner accumulates resource metadata from a Kubernetes YAML document.
type k8sScanner struct {
	path       string
	chunks     []DocChunk
	apiVersion string
	kind       string
	name       string
	inMetadata bool
}

// scan processes a single line of a Kubernetes manifest.
func (s *k8sScanner) scan(line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return
	}
	if trimmed == "---" {
		s.flush()
		return
	}

	indent := len(line) - len(strings.TrimLeft(line, " \t"))

	if indent == 0 {
		s.topLevel(trimmed)
		return
	}
	if indent == 2 && s.inMetadata {
		if strings.HasPrefix(trimmed, "name:") {
			s.name = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "name:")), `"'`)
		}
	}
}

// topLevel handles a top-level key of the manifest.
func (s *k8sScanner) topLevel(trimmed string) {
	switch {
	case strings.HasPrefix(trimmed, "apiVersion:"):
		s.apiVersion = strings.TrimSpace(strings.TrimPrefix(trimmed, "apiVersion:"))
	case strings.HasPrefix(trimmed, "kind:"):
		s.flush()
		s.kind = strings.TrimSpace(strings.TrimPrefix(trimmed, "kind:"))
	case strings.HasPrefix(trimmed, "metadata:"):
		s.inMetadata = true
	default:
		s.inMetadata = false
	}
}

// flush emits a chunk for the current resource and resets its state.
func (s *k8sScanner) flush() {
	if s.kind == "" {
		return
	}
	name := s.kind
	if s.name != "" {
		name = s.kind + "/" + s.name
	}
	s.chunks = append(s.chunks, DocChunk{
		Source:    s.path,
		ChunkType: "doc_config",
		Name:      name,
		Content:   name,
		LineStart: 1,
		LineEnd:   1,
		Metadata: map[string]string{
			"config_type": "k8s_manifest",
			"kind":        s.kind,
			"name":        s.name,
			"api_version": s.apiVersion,
		},
	})
	s.apiVersion, s.kind, s.name, s.inMetadata = "", "", "", false
}
