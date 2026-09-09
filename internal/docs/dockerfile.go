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

	composeServiceRegex = regexp.MustCompile(`^  (\w[\w-]*):`)
	topLevelKeyRegex    = regexp.MustCompile(`^([A-Za-z_][\w-]*):`)

	makefileTargetRegex = regexp.MustCompile(`^([\w/-]+)\s*:\s*(.*)`)
	jenkinsStageRegex   = regexp.MustCompile(`^\s*stage\s*\(\s*["']([^"']+)["']`)
)

// Collect extracts build stages, CI jobs, and Makefile targets from config files.
func (c *DockerfileCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	text := string(content)
	lines := strings.Split(text, "\n")
	return c.collectFile(path, filepath.Base(path), text, lines), nil
}

// collectFile routes a file to the collector matching its type.
func (c *DockerfileCollector) collectFile(path, base, text string, lines []string) []DocChunk {
	switch {
	case isDockerfile(base):
		return c.collectDockerfile(path, lines)
	case base == ".gitlab-ci.yml":
		return c.collectGitlab(path, text, lines)
	case isCircleCI(base, path):
		return c.collectCircleCI(path, text, lines)
	case isYamlFile(base):
		return c.collectYaml(path, base, text, lines)
	case isMakefile(base):
		return c.collectMakefile(path, lines)
	case base == "Jenkinsfile":
		return c.collectJenkinsfile(path, lines)
	}
	return nil
}

// collectGitlab handles .gitlab-ci.yml pipelines.
func (c *DockerfileCollector) collectGitlab(path, text string, lines []string) []DocChunk {
	if !containsAny(text, "stages:", "jobs:", "image:") {
		return nil
	}
	return c.collectGitlabCI(path, lines)
}

// collectCircleCI handles .circleci/config.yml pipelines.
func (c *DockerfileCollector) collectCircleCI(path, text string, lines []string) []DocChunk {
	if !strings.Contains(text, "jobs:") {
		return nil
	}
	return c.collectCIWorkflow(path, lines)
}

// collectYaml routes a generic .yml/.yaml file to the compose or CI collector.
func (c *DockerfileCollector) collectYaml(path, base, text string, lines []string) []DocChunk {
	switch {
	case isComposeConfig(base):
		return c.collectCompose(path, lines)
	case strings.Contains(path, ".github/workflows") || strings.Contains(text, "jobs:"):
		return c.collectCIWorkflow(path, lines)
	}
	return nil
}

// containsAny reports whether text contains any of the given substrings.
func containsAny(text string, subs ...string) bool {
	for _, s := range subs {
		if strings.Contains(text, s) {
			return true
		}
	}
	return false
}

// isDockerfile reports whether base is a Dockerfile (with optional suffix).
func isDockerfile(base string) bool {
	return base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.")
}

// isCircleCI reports whether the path is a CircleCI config file.
func isCircleCI(base, path string) bool {
	return strings.HasPrefix(base, ".circleci") || (strings.Contains(path, ".circleci/") && base == "config.yml")
}

// isYamlFile reports whether base has a .yml or .yaml extension.
func isYamlFile(base string) bool {
	return strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml")
}

// isMakefile reports whether base is a Makefile or Justfile.
func isMakefile(base string) bool {
	return base == "Makefile" || base == "makefile" || base == "Justfile" || base == "justfile"
}

// isComposeConfig reports whether base is a docker-compose configuration filename.
func isComposeConfig(base string) bool {
	base = strings.ToLower(base)
	return strings.Contains(base, "docker-compose") || base == "compose.yml" || base == "compose.yaml"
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

// composeScanner accumulates service definitions from a docker-compose file.
type composeScanner struct {
	path       string
	chunks     []DocChunk
	inServices bool
	name       string
	image      string
	ports      []string
	env        []string
	section    string
}

// collectCompose extracts services and their image/ports/environment from a
// docker-compose file. It only emits chunks when a top-level `services:` key
// is present, and captures each service plus metadata on child keys.
func (c *DockerfileCollector) collectCompose(path string, lines []string) []DocChunk {
	s := &composeScanner{path: path}
	for i, line := range lines {
		s.scan(i, line)
	}
	s.flush(len(lines))
	return s.chunks
}

// scan processes a single line of a docker-compose file.
func (s *composeScanner) scan(i int, line string) {
	content := strings.TrimSpace(line)
	if content == "" || strings.HasPrefix(content, "#") {
		return
	}

	indent := len(line) - len(strings.TrimLeft(line, " \t"))

	switch {
	case indent == 0:
		s.topLevel(content)
	case !s.inServices || indent < 2:
		return
	case indent == 2:
		s.service(i, line)
	case indent == 4:
		s.serviceKey(content)
	case indent >= 6 && s.section != "":
		s.listItem(content)
	}
}

// topLevel tracks whether we are inside the services section.
func (s *composeScanner) topLevel(content string) {
	s.inServices = content == "services:"
}

// service starts a new service definition, flushing the previous one.
func (s *composeScanner) service(i int, line string) {
	if m := composeServiceRegex.FindStringSubmatch(line); m != nil {
		s.flush(i)
		s.name = m[1]
		s.section = ""
	}
}

// serviceKey captures a child key of the current service.
func (s *composeScanner) serviceKey(content string) {
	switch {
	case strings.HasPrefix(content, "image:"):
		s.image = strings.TrimSpace(strings.TrimPrefix(content, "image:"))
		s.section = ""
	case content == "ports:":
		s.section = "ports"
	case content == "environment:":
		s.section = "environment"
	default:
		s.section = ""
	}
}

// listItem captures a list item under ports or environment.
func (s *composeScanner) listItem(content string) {
	item := strings.Trim(strings.TrimSpace(strings.TrimPrefix(content, "- ")), `"'`)
	switch s.section {
	case "ports":
		s.ports = append(s.ports, item)
	case "environment":
		s.env = append(s.env, item)
	}
}

// flush emits a chunk for the current service and resets its state.
func (s *composeScanner) flush(line int) {
	if s.name == "" {
		return
	}
	meta := map[string]string{"config_type": "compose_service"}
	if s.image != "" {
		meta["image"] = s.image
	}
	if len(s.ports) > 0 {
		meta["ports"] = strings.Join(s.ports, ",")
	}
	if len(s.env) > 0 {
		meta["environment"] = strings.Join(s.env, ",")
	}
	s.chunks = append(s.chunks, DocChunk{
		Source:    s.path,
		ChunkType: "doc_config",
		Name:      s.name,
		Content:   "Service: " + s.name,
		LineStart: line,
		LineEnd:   line,
		Metadata:  meta,
	})
	s.name, s.image, s.ports, s.env, s.section = "", "", nil, nil, ""
}

// collectGitlabCI extracts pipeline jobs from a .gitlab-ci.yml. GitLab jobs are
// top-level keys (no indentation); reserved top-level keys are skipped.
func (c *DockerfileCollector) collectGitlabCI(path string, lines []string) []DocChunk {
	reserved := map[string]bool{
		"stages": true, "variables": true, "image": true, "services": true,
		"default": true, "workflow": true, "include": true,
		"before_script": true, "after_script": true, "cache": true, "pages": true,
		"job": true,
	}

	var chunks []DocChunk
	for i, line := range lines {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		m := topLevelKeyRegex.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if reserved[m[1]] {
			continue
		}
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: "doc_config",
			Name:      m[1],
			Content:   "Job: " + m[1],
			LineStart: i + 1,
			LineEnd:   i + 1,
			Metadata:  map[string]string{"config_type": "ci_job"},
		})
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
