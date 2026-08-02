package docs

import (
	"path/filepath"
	"regexp"
	"strings"
)

func init() {
	Register(&DockerfileCollector{})
}

// DockerfileCollector extracts services, steps, and targets from
// Dockerfiles, CI/CD workflows, and Makefiles.
type DockerfileCollector struct{}

// Name returns the collector identifier for Dockerfile and CI files.
func (c *DockerfileCollector) Name() string { return "dockerfile" }

// Extensions returns the file extensions handled by the Dockerfile collector.
func (c *DockerfileCollector) Extensions() []string {
	return []string{"Dockerfile", ".yml", ".yaml", "Makefile", "makefile", "Justfile", "justfile"}
}

var (
	dockerfileFromRegex   = regexp.MustCompile(`^FROM\s+(\S+)(?:\s+AS\s+(\S+))?`)
	dockerfileRunRegex    = regexp.MustCompile(`^RUN\s+(.+)`)
	dockerfileExposeRegex = regexp.MustCompile(`^EXPOSE\s+(\d+)`)

	yamlJobRegex  = regexp.MustCompile(`^  (\w[\w-]*):`)
	yamlStepRegex = regexp.MustCompile(`^    -\s+(?:name:\s+)?(.+)`)
	yamlUsesRegex = regexp.MustCompile(`^\s+uses:\s+(.+)`)

	makefileTargetRegex = regexp.MustCompile(`^([\w/-]+)\s*:\s*(.*)`)
)

// Collect extracts build stages, CI jobs, and Makefile targets from config files.
func (c *DockerfileCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	text := string(content)
	lines := strings.Split(text, "\n")
	var chunks []DocChunk

	base := filepath.Base(path)

	switch {
	case base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile."):
		chunks = c.collectDockerfile(path, lines)
	case strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml"):
		if strings.Contains(path, ".github/workflows") || strings.Contains(text, "jobs:") {
			chunks = c.collectCIWorkflow(path, lines)
		}
	case base == "Makefile" || base == "makefile" || base == "Justfile" || base == "justfile":
		chunks = c.collectMakefile(path, lines)
	}

	return chunks, nil
}

func (c *DockerfileCollector) collectDockerfile(path string, lines []string) []DocChunk {
	var chunks []DocChunk

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		switch {
		case strings.HasPrefix(trimmed, "FROM"):
			chunks = append(chunks, c.parseDockerFrom(path, trimmed, i)...)
		case strings.HasPrefix(trimmed, "RUN"):
			chunks = append(chunks, c.parseDockerRun(path, trimmed, i)...)
		case strings.HasPrefix(trimmed, "EXPOSE"):
			chunks = append(chunks, c.parseDockerExpose(path, trimmed, i)...)
		}
	}

	return chunks
}

func (c *DockerfileCollector) parseDockerFrom(path, trimmed string, lineIndex int) []DocChunk {
	m := dockerfileFromRegex.FindStringSubmatch(trimmed)
	if m == nil {
		return nil
	}
	name := m[1]
	if m[2] != "" {
		name = m[2] + " (from " + m[1] + ")"
	}
	return []DocChunk{{
		Source:    path,
		ChunkType: "doc_config",
		Name:      name,
		Content:   trimmed,
		LineStart: lineIndex + 1,
		LineEnd:   lineIndex + 1,
		Metadata:  map[string]string{"config_type": "docker_stage"},
	}}
}

func (c *DockerfileCollector) parseDockerRun(path, trimmed string, lineIndex int) []DocChunk {
	m := dockerfileRunRegex.FindStringSubmatch(trimmed)
	if m == nil {
		return nil
	}
	return []DocChunk{{
		Source:    path,
		ChunkType: "doc_config",
		Name:      "run",
		Content:   m[1],
		LineStart: lineIndex + 1,
		LineEnd:   lineIndex + 1,
		Metadata:  map[string]string{"config_type": "docker_command"},
	}}
}

func (c *DockerfileCollector) parseDockerExpose(path, trimmed string, lineIndex int) []DocChunk {
	m := dockerfileExposeRegex.FindStringSubmatch(trimmed)
	if m == nil {
		return nil
	}
	return []DocChunk{{
		Source:    path,
		ChunkType: "doc_config",
		Name:      "port " + m[1],
		Content:   trimmed,
		LineStart: lineIndex + 1,
		LineEnd:   lineIndex + 1,
		Metadata:  map[string]string{"config_type": "docker_port"},
	}}
}

func (c *DockerfileCollector) collectCIWorkflow(path string, lines []string) []DocChunk {
	var chunks []DocChunk
	currentJob := ""

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Detect job names (2-space indent, followed by colon)
		if m := yamlJobRegex.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, "    ") {
			currentJob = m[1]
			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_config",
				Name:      currentJob,
				Content:   "Job: " + currentJob,
				LineStart: i + 1,
				LineEnd:   i + 1,
				Metadata:  map[string]string{"config_type": "ci_job"},
			})
			continue
		}

		// Detect steps (4-space indent)
		if strings.HasPrefix(line, "    - ") {
			stepName := strings.TrimPrefix(trimmed, "- ")
			if m := yamlStepRegex.FindStringSubmatch(line); m != nil {
				stepName = m[1]
			}

			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_config",
				Name:      currentJob + "/" + stepName,
				Content:   stepName,
				LineStart: i + 1,
				LineEnd:   i + 1,
				Metadata: map[string]string{
					"config_type": "ci_step",
					"job":         currentJob,
				},
			})

			// Detect action usage
			if m := yamlUsesRegex.FindStringSubmatch(line); m != nil {
				chunks = append(chunks, DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      m[1],
					Content:   m[1],
					LineStart: i + 1,
					LineEnd:   i + 1,
					Metadata: map[string]string{
						"config_type": "ci_action",
						"job":         currentJob,
					},
				})
			}
		}
	}

	return chunks
}

func (c *DockerfileCollector) collectMakefile(path string, lines []string) []DocChunk {
	var chunks []DocChunk

	for i, line := range lines {
		if m := makefileTargetRegex.FindStringSubmatch(line); m != nil {
			target := m[1]
			deps := strings.TrimSpace(m[2])
			if target == "" || strings.HasPrefix(target, ".") {
				continue
			}
			content := target
			if deps != "" {
				content += ": " + deps
			}
			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_config",
				Name:      target,
				Content:   content,
				LineStart: i + 1,
				LineEnd:   i + 1,
				Metadata: map[string]string{
					"config_type": "make_target",
				},
			})
		}
	}

	return chunks
}
