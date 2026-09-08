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
	return []string{"Dockerfile", ".yml", ".yaml", "Makefile", "makefile", "Justfile", "justfile", "Jenkinsfile"}
}

var (
	dockerfileFromRegex   = regexp.MustCompile(`^FROM\s+(\S+)(?:\s+AS\s+(\S+))?`)
	dockerfileRunRegex    = regexp.MustCompile(`^RUN\s+(.+)`)
	dockerfileExposeRegex = regexp.MustCompile(`^EXPOSE\s+(\d+)`)

	yamlJobRegex  = regexp.MustCompile(`^  (\w[\w-]*):`)
	yamlStepRegex = regexp.MustCompile(`^    -\s+(?:name:\s+)?(.+)`)
	yamlUsesRegex = regexp.MustCompile(`^\s+uses:\s+(.+)`)

	makefileTargetRegex = regexp.MustCompile(`^([\w/-]+)\s*:\s*(.*)`)
	jenkinsStageRegex   = regexp.MustCompile(`^\s*stage\s*\(\s*["']([^"']+)["']`)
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
	case base == "Jenkinsfile":
		chunks = c.collectJenkinsfile(path, lines)
	}

	return chunks, nil
}

func (c *DockerfileCollector) collectDockerfile(path string, lines []string) []DocChunk {
	return collectLineChunksFromLines(path, lines, func(line string) bool {
		trimmed := strings.TrimSpace(line)
		return trimmed == "" || strings.HasPrefix(trimmed, "#")
	},
		LineRule{
			Name:      "dockerfile-from",
			Match:     dockerfileFromRegex,
			ChunkType: "doc_config",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				name := sub[1]
				if sub[2] != "" {
					name = sub[2] + " (from " + sub[1] + ")"
				}
				return DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      name,
					Content:   strings.TrimSpace(sub[0]),
					LineStart: line,
					LineEnd:   line,
					Metadata:  map[string]string{"config_type": "docker_stage"},
				}, true
			},
		},
		LineRule{
			Name:      "dockerfile-run",
			Match:     dockerfileRunRegex,
			ChunkType: "doc_config",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				return DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      "run",
					Content:   sub[1],
					LineStart: line,
					LineEnd:   line,
					Metadata:  map[string]string{"config_type": "docker_command"},
				}, true
			},
		},
		LineRule{
			Name:      "dockerfile-expose",
			Match:     dockerfileExposeRegex,
			ChunkType: "doc_config",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				return DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      "port " + sub[1],
					Content:   strings.TrimSpace(sub[0]),
					LineStart: line,
					LineEnd:   line,
					Metadata:  map[string]string{"config_type": "docker_port"},
				}, true
			},
		},
	)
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
	return collectLineChunksFromLines(path, lines, nil,
		LineRule{
			Name:      "makefile-target",
			Match:     makefileTargetRegex,
			ChunkType: "doc_config",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				target := sub[1]
				deps := strings.TrimSpace(sub[2])
				if target == "" || strings.HasPrefix(target, ".") {
					return DocChunk{}, false
				}
				content := target
				if deps != "" {
					content += ": " + deps
				}
				return DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      target,
					Content:   content,
					LineStart: line,
					LineEnd:   line,
					Metadata:  map[string]string{"config_type": "make_target"},
				}, true
			},
		},
	)
}

// collectJenkinsfile extracts pipeline stages from a Jenkinsfile.
func (c *DockerfileCollector) collectJenkinsfile(path string, lines []string) []DocChunk {
	return collectLineChunksFromLines(path, lines, func(line string) bool {
		trimmed := strings.TrimSpace(line)
		return trimmed == "" || strings.HasPrefix(trimmed, "//")
	},
		LineRule{
			Name:      "jenkins-stage",
			Match:     jenkinsStageRegex,
			ChunkType: "doc_config",
			Build: func(path string, line int, sub []string) (DocChunk, bool) {
				return DocChunk{
					Source:    path,
					ChunkType: "doc_config",
					Name:      sub[1],
					Content:   "Stage: " + sub[1],
					LineStart: line,
					LineEnd:   line,
					Metadata:  map[string]string{"config_type": "ci_stage"},
				}, true
			},
		},
	)
}

// collectLineChunksFromLines applies line rules to an already-split list of lines.
func collectLineChunksFromLines(path string, lines []string, skip func(string) bool, rules ...LineRule) []DocChunk {
	return collectLineChunks(path, []byte(strings.Join(lines, "\n")), skip, rules...)
}
