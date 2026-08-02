package docs

import (
	"regexp"
	"strings"
)

func init() {
	Register(&MermaidCollector{})
}

// MermaidCollector extracts diagram definitions from Mermaid and PlantUML files.
type MermaidCollector struct{}

// Name returns the collector identifier for Mermaid files.
func (c *MermaidCollector) Name() string { return "mermaid" }

// Extensions returns the file extensions handled by the Mermaid collector.
func (c *MermaidCollector) Extensions() []string {
	return []string{".mmd", ".puml", ".plantuml", ".mermaid"}
}

var (
	mermaidDiagramRegex = regexp.MustCompile(`(?m)^(graph|flowchart|sequenceDiagram|classDiagram|stateDiagram|erDiagram|gantt|pie|gitGraph|journey)\s`)
	mermaidNodeRegex    = regexp.MustCompile(`(\w+)(?:\[([^\]]*)\]|\{([^}]*)\}|\(([^)]*)\)|>"([^"]*)")`)
)

// Collect extracts diagram definitions from Mermaid and PlantUML files.
func (c *MermaidCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	text := string(content)
	lines := strings.Split(text, "\n")
	var chunks []DocChunk

	ext := strings.ToLower(strings.TrimPrefix(getExt(path), "."))

	switch ext {
	case "mmd", "mermaid":
		chunks = c.collectMermaid(path, text, lines)
	case "puml", "plantuml":
		chunks = c.collectPlantUML(path, text, lines)
	}

	return chunks, nil
}

func (c *MermaidCollector) collectMermaid(path, text string, lines []string) []DocChunk {
	var chunks []DocChunk

	// Find diagram type
	if m := mermaidDiagramRegex.FindString(text); m != "" {
		parts := strings.Fields(m)
		diagramType := parts[0]
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: "doc_diagram",
			Name:      diagramType,
			Content:   text,
			LineStart: 1,
			LineEnd:   len(lines),
			Metadata: map[string]string{
				"diagram_type": diagramType,
				"format":       "mermaid",
			},
		})
	}

	// Extract node definitions
	seen := make(map[string]bool)
	for _, match := range mermaidNodeRegex.FindAllStringSubmatch(text, -1) {
		id := match[1]
		label := match[2]
		if label == "" {
			label = match[3]
		}
		if label == "" {
			label = match[4]
		}
		if label == "" {
			label = match[5]
		}
		if label == "" || seen[id] {
			continue
		}
		seen[id] = true
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: "doc_diagram",
			Name:      id,
			Content:   label,
			LineStart: 0,
			LineEnd:   0,
			Metadata: map[string]string{
				"diagram_type": "node",
				"format":       "mermaid",
				"label":        label,
			},
		})
	}

	return chunks
}

func (c *MermaidCollector) collectPlantUML(path, text string, lines []string) []DocChunk {
	chunks := make([]DocChunk, 0, 1)

	// Detect PlantUML diagram type
	diagramType := "unknown"
	if strings.Contains(text, "@startuml") {
		switch {
		case strings.Contains(text, "participant") || strings.Contains(text, "->"):
			diagramType = "sequence"
		case strings.Contains(text, "|"):
			diagramType = "activity"
		default:
			diagramType = "class"
		}
	}

	chunks = append(chunks, DocChunk{
		Source:    path,
		ChunkType: "doc_diagram",
		Name:      diagramType,
		Content:   text,
		LineStart: 1,
		LineEnd:   len(lines),
		Metadata: map[string]string{
			"diagram_type": diagramType,
			"format":       "plantuml",
		},
	})

	return chunks
}

func getExt(path string) string {
	if i := strings.LastIndex(path, "."); i >= 0 {
		return path[i:]
	}
	return ""
}
