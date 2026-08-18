package docs

import (
	"encoding/json"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
)

const chunkTypeDocDependency = "doc_dependency"

func init() {
	Register(&DependencyCollector{})
}

// DependencyCollector extracts package names, versions, and purposes
// from dependency manifest files.
type DependencyCollector struct{}

// Name returns the collector identifier for dependency manifest files.
func (c *DependencyCollector) Name() string { return "deps" }

// Extensions returns the file extensions handled by the dependency collector.
func (c *DependencyCollector) Extensions() []string {
	return []string{"go.mod", "package.json", "pom.xml", "Cargo.toml"}
}

var (
	mavenDepRegex   = regexp.MustCompile(`(?s)<dependency>.*?</dependency>`)
	mavenFieldRegex = regexp.MustCompile(`<(\w+)>([^<]+)</`)
	cargoDepRegex   = regexp.MustCompile(`^(\w+)\s*=\s*"(.+)"`)
)

// Collect extracts package names, versions, and dependencies from manifest files.
func (c *DependencyCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	var chunks []DocChunk

	switch {
	case strings.HasSuffix(path, "go.mod"):
		chunks = c.collectGoMod(path, content)
	case strings.HasSuffix(path, "package.json"):
		chunks = c.collectPackageJSON(path, content)
	case strings.HasSuffix(path, "pom.xml"):
		chunks = c.collectPomXML(path, content)
	case strings.HasSuffix(path, "Cargo.toml"):
		chunks = c.collectCargo(path, content)
	}

	return chunks, nil
}

func (c *DependencyCollector) collectGoMod(path string, content []byte) []DocChunk {
	var chunks []DocChunk

	file, err := modfile.Parse("go.mod", content, nil)
	if err != nil {
		return chunks
	}

	// Module declaration
	if file.Module != nil {
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      file.Module.Mod.Path,
			Content:   file.Module.Mod.Path,
			LineStart: file.Module.Syntax.Start.Line,
			LineEnd:   file.Module.Syntax.End.Line,
			Metadata: map[string]string{
				"dep_type": "module",
			},
		})
	}

	// Require statements
	for _, req := range file.Require {
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      req.Mod.Path,
			Content:   req.Mod.Path + " v" + req.Mod.Version,
			LineStart: req.Syntax.Start.Line,
			LineEnd:   req.Syntax.End.Line,
			Metadata: map[string]string{
				"dep_type": "require",
				"version":  req.Mod.Version,
				"indirect": boolToString(req.Indirect),
			},
		})
	}

	return chunks
}

func (c *DependencyCollector) collectPackageJSON(path string, content []byte) []DocChunk {
	var chunks []DocChunk

	var pkg struct {
		Name         string            `json:"name"`
		Version      string            `json:"version"`
		Dependencies map[string]string `json:"dependencies"`
		DevDeps      map[string]string `json:"devDependencies"`
	}

	if err := json.Unmarshal(content, &pkg); err != nil {
		return chunks
	}

	if pkg.Name != "" {
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      pkg.Name,
			Content:   pkg.Name + "@" + pkg.Version,
			LineStart: 1,
			LineEnd:   1,
			Metadata: map[string]string{
				"dep_type": "package",
				"version":  pkg.Version,
			},
		})
	}

	for name, version := range pkg.Dependencies {
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      name,
			Content:   name + " " + version,
			LineStart: 0,
			LineEnd:   0,
			Metadata: map[string]string{
				"dep_type": "npm_dep",
				"version":  version,
			},
		})
	}

	for name, version := range pkg.DevDeps {
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      name,
			Content:   name + " " + version,
			LineStart: 0,
			LineEnd:   0,
			Metadata: map[string]string{
				"dep_type": "npm_dev_dep",
				"version":  version,
			},
		})
	}

	return chunks
}

func (c *DependencyCollector) collectPomXML(path string, content []byte) []DocChunk {
	var chunks []DocChunk
	text := string(content)

	// Extract project-level coordinates
	fields := extractMavenFields(text)
	groupId := fields["groupId"]
	artifactId := fields["artifactId"]
	version := fields["version"]

	if groupId != "" && artifactId != "" {
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      groupId + ":" + artifactId,
			Content:   groupId + ":" + artifactId + " " + version,
			LineStart: 1,
			LineEnd:   1,
			Metadata: map[string]string{
				"dep_type": "maven_project",
				"version":  version,
			},
		})
	}

	// Extract dependencies
	for _, match := range mavenDepRegex.FindAllStringIndex(text, -1) {
		depBlock := text[match[0]:match[1]]
		depFields := extractMavenFields(depBlock)
		g := depFields["groupId"]
		a := depFields["artifactId"]
		v := depFields["version"]

		if g != "" && a != "" {
			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: chunkTypeDocDependency,
				Name:      g + ":" + a,
				Content:   g + ":" + a + " " + v,
				LineStart: 0,
				LineEnd:   0,
				Metadata: map[string]string{
					"dep_type": "maven_dep",
					"version":  v,
				},
			})
		}
	}

	return chunks
}

func (c *DependencyCollector) collectCargo(path string, content []byte) []DocChunk {
	var chunks []DocChunk
	lines := strings.Split(string(content), "\n")

	inPackage := false
	inDeps := false
	pkgName := ""
	pkgVersion := ""

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		if trimmed == "[package]" {
			inPackage = true
			inDeps = false
			continue
		}
		if strings.HasPrefix(trimmed, "[") {
			inPackage = false
			inDeps = trimmed == "[dependencies]"
			continue
		}

		if inPackage {
			pkgName, pkgVersion = c.parseCargoPackageField(trimmed, pkgName, pkgVersion)
		}

		if inDeps {
			chunks = append(chunks, c.parseCargoDepLine(path, trimmed, i)...)
		}
	}

	if pkgName != "" {
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      pkgName,
			Content:   pkgName + " v" + pkgVersion,
			LineStart: 1,
			LineEnd:   1,
			Metadata: map[string]string{
				"dep_type": "package",
				"version":  pkgVersion,
			},
		})
	}

	return chunks
}

func (c *DependencyCollector) parseCargoPackageField(trimmed, pkgName, pkgVersion string) (string, string) {
	if m := cargoDepRegex.FindStringSubmatch(trimmed); m != nil {
		switch m[1] {
		case "name":
			return m[2], pkgVersion
		case "version":
			return pkgName, m[2]
		}
	}
	return pkgName, pkgVersion
}

func (c *DependencyCollector) parseCargoDepLine(path, trimmed string, lineIndex int) []DocChunk {
	if m := cargoDepRegex.FindStringSubmatch(trimmed); m != nil {
		return []DocChunk{{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      m[1],
			Content:   m[1] + " " + m[2],
			LineStart: lineIndex + 1,
			LineEnd:   lineIndex + 1,
			Metadata: map[string]string{
				"dep_type": "cargo_dep",
				"version":  m[2],
			},
		}}
	}
	return nil
}

func extractMavenFields(block string) map[string]string {
	fields := make(map[string]string)
	for _, match := range mavenFieldRegex.FindAllStringSubmatch(block, -1) {
		fields[match[1]] = match[2]
	}
	return fields
}

func boolToString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
