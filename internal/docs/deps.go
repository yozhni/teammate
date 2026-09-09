package docs

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
)

// chunkTypeDocDependency represents an individual dependency (package name + version).
const chunkTypeDocDependency = "doc_dependency"

// chunkTypeDocDependencyEdge represents a dependency relationship between two packages.
const chunkTypeDocDependencyEdge = "doc_dep_edge"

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
	return []string{
		"go.mod", "package.json", "pom.xml", "Cargo.toml",
		"package-lock.json", "npm-shrinkwrap.json",
		"yarn.lock", "pnpm-lock.yaml", "poetry.lock",
		"Pipfile.lock", "requirements.txt",
		"Gemfile", "build.gradle", "pyproject.toml",
	}
}

var (
	mavenDepRegex   = regexp.MustCompile(`(?s)<dependency>.*?</dependency>`)
	mavenFieldRegex = regexp.MustCompile(`<(\w+)>([^<]+)</`)
	cargoDepRegex   = regexp.MustCompile(`^(\w+)\s*=\s*"(.+)"`)
	gemfileRegex    = regexp.MustCompile(`^\s*gem\s+["']([^"']+)["']\s*(?:,\s*["']([^"']+)["'])?`)
	gradleRegex     = regexp.MustCompile(`^\s*(\w+)\s+["']([^"']+)["']`)
)

// Collect extracts package names, versions, and dependencies from manifest files.
func (c *DependencyCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	base := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		base = path[i+1:]
	}

	switch base {
	case "go.mod":
		return c.collectGoMod(path, content), nil
	case "package.json":
		return c.collectPackageJSON(path, content), nil
	case "pom.xml":
		return c.collectPomXML(path, content), nil
	case "Cargo.toml":
		return c.collectCargo(path, content), nil
	case "package-lock.json", "npm-shrinkwrap.json":
		return c.collectPackageLock(path, content), nil
	case "yarn.lock":
		return c.collectYarnLock(path, content), nil
	case "pnpm-lock.yaml":
		return c.collectPnpmLock(path, content), nil
	case "poetry.lock":
		return c.collectPoetryLock(path, content), nil
	case "Pipfile.lock":
		return c.collectPipfileLock(path, content), nil
	case "requirements.txt":
		return c.collectRequirementsTxt(path, content), nil
	case "Gemfile":
		return c.collectGemfile(path, content), nil
	case "build.gradle":
		return c.collectGradle(path, content), nil
	case "pyproject.toml":
		return c.collectPyproject(path, content), nil
	}

	return nil, nil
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

// makeDepEdgeChunk creates a dependency edge chunk.
func makeDepEdgeChunk(path, parent, parentVersion, child, childVersionRange string) DocChunk {
	return DocChunk{
		Source:    path,
		ChunkType: chunkTypeDocDependencyEdge,
		Name:      parent + "->" + child,
		Content:   parent + " " + parentVersion + " depends on " + child + " " + childVersionRange,
		LineStart: 1,
		LineEnd:   1,
		Metadata: map[string]string{
			"dep_type":            "npm_lock_edge",
			"parent":              parent,
			"parent_version":      parentVersion,
			"child":               child,
			"child_version_range": childVersionRange,
		},
	}
}

// pyprojectScanner accumulates metadata and dependencies from pyproject.toml.
type pyprojectScanner struct {
	path       string
	chunks     []DocChunk
	name       string
	version    string
	collecting string
	items      []string
}

// collectPyproject extracts project metadata and dependencies from pyproject.toml
// (PEP 621). It is TOML section-aware: arrays under [project] dependencies,
// [project.optional-dependencies], and [build-system] requires are parsed.
func (c *DependencyCollector) collectPyproject(path string, content []byte) []DocChunk {
	s := &pyprojectScanner{path: path}
	for _, raw := range strings.Split(string(content), "\n") {
		s.scan(strings.TrimSpace(raw))
	}
	s.flushArray()
	if s.name != "" || s.version != "" {
		s.chunks = append(s.chunks, DocChunk{
			Source:    s.path,
			ChunkType: chunkTypeDocDependency,
			Name:      s.name,
			Content:   s.name + " " + s.version,
			LineStart: 1,
			LineEnd:   1,
			Metadata: map[string]string{
				"dep_type": "python_package",
				"version":  s.version,
			},
		})
	}
	return s.chunks
}

// scan processes a single line of a pyproject.toml file.
func (s *pyprojectScanner) scan(line string) {
	if line == "" || strings.HasPrefix(line, "#") {
		return
	}

	if isSectionHeader(line) {
		s.flushArray()
		s.collecting = ""
		return
	}

	if s.collecting != "" {
		s.collectArrayLine(line)
		return
	}

	s.keyValue(line)
}

// isSectionHeader reports whether line is a TOML section header like "[project]".
func isSectionHeader(line string) bool {
	return strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]")
}

// collectArrayLine consumes a line within a multi-line TOML array.
func (s *pyprojectScanner) collectArrayLine(line string) {
	if i := strings.Index(line, "]"); i >= 0 {
		if before := strings.TrimSpace(line[:i]); before != "" {
			s.items = append(s.items, pyArrayItems(before)...)
		}
		s.flushArray()
		s.collecting = ""
		return
	}
	s.items = append(s.items, pyArrayItems(line)...)
}

// keyValue handles a single key = value assignment.
func (s *pyprojectScanner) keyValue(line string) {
	eq := strings.Index(line, "=")
	if eq < 0 {
		return
	}
	key := strings.TrimSpace(line[:eq])
	val := strings.TrimSpace(line[eq+1:])

	if strings.HasPrefix(val, "[") {
		s.startArray(key, val)
		return
	}
	switch key {
	case "name":
		s.name = strings.Trim(val, `"'`)
	case "version":
		s.version = strings.Trim(val, `"'`)
	}
}

// startArray begins collecting an array value, handling the inline case.
func (s *pyprojectScanner) startArray(key, val string) {
	rest := strings.TrimSpace(strings.TrimPrefix(val, "["))
	s.collecting = key
	if i := strings.Index(rest, "]"); i >= 0 {
		if before := strings.TrimSpace(rest[:i]); before != "" {
			s.items = append(s.items, pyArrayItems(before)...)
		}
		s.flushArray()
		s.collecting = ""
		return
	}
	if rest != "" {
		s.items = append(s.items, pyArrayItems(rest)...)
	}
}

// flushArray emits chunks for all collected array items.
func (s *pyprojectScanner) flushArray() {
	for _, item := range s.items {
		n, ver := pyDepNameVersion(item)
		depType := "pyproject_dep"
		if s.collecting == "requires" {
			depType = "pyproject_build_dep"
		}
		s.chunks = append(s.chunks, DocChunk{
			Source:    s.path,
			ChunkType: chunkTypeDocDependency,
			Name:      n,
			Content:   item,
			LineStart: 1,
			LineEnd:   1,
			Metadata: map[string]string{
				"dep_type": depType,
				"version":  ver,
			},
		})
	}
	s.items = nil
}

// pyArrayItems splits a comma-separated TOML array fragment into trimmed,
// quote-stripped items.
func pyArrayItems(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		p := strings.Trim(strings.TrimSpace(part), `"'`)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// pyDepNameVersion splits a dependency spec into name and version constraint.
func pyDepNameVersion(spec string) (string, string) {
	if m := pyDepNameRegex.FindStringSubmatch(spec); m != nil {
		return m[1], strings.TrimSpace(m[2])
	}
	return spec, ""
}

// packageLockEntry represents a single entry in package-lock.json v2/v3.
type packageLockEntry struct {
	Version      string            `json:"version"`
	Dependencies map[string]string `json:"dependencies"`
}

// packageLockV1Entry represents a single entry in package-lock.json v1.
type packageLockV1Entry struct {
	Version  string            `json:"version"`
	Requires map[string]string `json:"requires"`
}

// collectPackageLock parses npm package-lock.json (v1, v2, v3).
func (c *DependencyCollector) collectPackageLock(path string, content []byte) []DocChunk {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(content, &raw); err != nil {
		return nil
	}

	if packagesRaw, ok := raw["packages"]; ok {
		return c.parsePackageLockV2V3(path, packagesRaw)
	}
	if depsRaw, ok := raw["dependencies"]; ok {
		return c.parsePackageLockV1(path, depsRaw)
	}
	return nil
}

func (c *DependencyCollector) parsePackageLockV2V3(path string, packagesRaw json.RawMessage) []DocChunk {
	var packages map[string]*packageLockEntry
	if err := json.Unmarshal(packagesRaw, &packages); err != nil {
		return nil
	}

	var chunks []DocChunk
	for key, pkg := range packages {
		if key == "" {
			continue
		}
		name := strings.TrimPrefix(key, "node_modules/")
		version := pkg.Version
		if name == "" || version == "" {
			continue
		}
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      name,
			Content:   name + " " + version,
			LineStart: 1,
			LineEnd:   1,
			Metadata: map[string]string{
				"dep_type": "npm_lock",
				"version":  version,
			},
		})

		for child, versionRange := range pkg.Dependencies {
			chunks = append(chunks, makeDepEdgeChunk(path, name, version, child, versionRange))
		}
	}
	return chunks
}

func (c *DependencyCollector) parsePackageLockV1(path string, depsRaw json.RawMessage) []DocChunk {
	var deps map[string]*packageLockV1Entry
	if err := json.Unmarshal(depsRaw, &deps); err != nil {
		return nil
	}

	var chunks []DocChunk
	for name, dep := range deps {
		version := dep.Version
		if version == "" {
			continue
		}
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      name,
			Content:   name + " " + version,
			LineStart: 1,
			LineEnd:   1,
			Metadata: map[string]string{
				"dep_type": "npm_lock",
				"version":  version,
			},
		})

		for child, versionRange := range dep.Requires {
			chunks = append(chunks, makeDepEdgeChunk(path, name, version, child, versionRange))
		}
	}
	return chunks
}

var yarnLockEntry = regexp.MustCompile(`(?m)^"?([a-zA-Z0-9._/-]+)@[^:]+:\s*\n\s+version\s+"([^"]+)"`)

func (c *DependencyCollector) collectYarnLock(path string, content []byte) []DocChunk {
	var chunks []DocChunk
	seen := make(map[string]bool)

	for _, match := range yarnLockEntry.FindAllStringSubmatch(string(content), -1) {
		name := match[1]
		version := match[2]
		if name == "" || version == "" || seen[name] {
			continue
		}
		seen[name] = true
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      name,
			Content:   name + " " + version,
			LineStart: 1,
			LineEnd:   1,
			Metadata: map[string]string{
				"dep_type": "yarn_lock",
				"version":  version,
			},
		})
	}
	return chunks
}

var pnpmPkgVersion = regexp.MustCompile(`^\s+(/[^@]+)@[^:]+:\s*$`)
var pnpmVersion = regexp.MustCompile(`^\s+version:\s+(.+)$`)

func (c *DependencyCollector) collectPnpmLock(path string, content []byte) []DocChunk {
	lines := strings.Split(string(content), "\n")
	seen := make(map[string]bool)

	chunks := c.parsePnpmFormat1(path, lines, seen)
	if len(chunks) > 0 {
		return chunks
	}
	return c.parsePnpmFormat2(path, lines, seen)
}

func (c *DependencyCollector) parsePnpmFormat1(path string, lines []string, seen map[string]bool) []DocChunk {
	var chunks []DocChunk
	for i := 0; i < len(lines)-1; i++ {
		pkgMatch := pnpmPkgVersion.FindStringSubmatch(lines[i])
		if pkgMatch == nil {
			continue
		}
		chunks = append(chunks, c.findPnpmVersion(path, lines, i, pkgMatch[1], seen)...)
	}
	return chunks
}

func (c *DependencyCollector) parsePnpmFormat2(path string, lines []string, seen map[string]bool) []DocChunk {
	var chunks []DocChunk
	for i := 0; i < len(lines)-1; i++ {
		if !strings.HasPrefix(lines[i], "  ") || strings.HasPrefix(lines[i], "    ") {
			continue
		}
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasSuffix(trimmed, ":") || strings.Contains(trimmed, " ") {
			continue
		}
		name := strings.TrimSuffix(trimmed, ":")
		if name == "" || seen[name] {
			continue
		}
		chunks = append(chunks, c.findPnpmVersion(path, lines, i, name, seen)...)
	}
	return chunks
}

func (c *DependencyCollector) findPnpmVersion(path string, lines []string, start int, name string, seen map[string]bool) []DocChunk {
	for j := start + 1; j < len(lines) && j < start+5; j++ {
		if !strings.HasPrefix(lines[j], "    ") {
			break
		}
		verMatch := pnpmVersion.FindStringSubmatch(lines[j])
		if verMatch != nil {
			version := strings.Trim(verMatch[1], "\"")
			if seen[name] {
				return nil
			}
			seen[name] = true
			return []DocChunk{{
				Source:    path,
				ChunkType: chunkTypeDocDependency,
				Name:      name,
				Content:   name + " " + version,
				LineStart: start + 1,
				LineEnd:   j + 1,
				Metadata: map[string]string{
					"dep_type": "pnpm_lock",
					"version":  version,
				},
			}}
		}
	}
	return nil
}

var poetryPkgName = regexp.MustCompile(`^name\s*=\s*"(.+)"`)
var poetryPkgVersion = regexp.MustCompile(`^version\s*=\s*"(.+)"`)

func (c *DependencyCollector) collectPoetryLock(path string, content []byte) []DocChunk {
	var chunks []DocChunk
	lines := strings.Split(string(content), "\n")

	inPackage := false
	name := ""

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		if trimmed == "[[package]]" {
			inPackage = false
			name = ""
			continue
		}

		if strings.HasPrefix(trimmed, "[") {
			inPackage = false
			continue
		}

		if !inPackage {
			if m := poetryPkgName.FindStringSubmatch(trimmed); m != nil {
				name = m[1]
				inPackage = true
			}
			continue
		}

		if m := poetryPkgVersion.FindStringSubmatch(trimmed); m != nil && name != "" {
			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: chunkTypeDocDependency,
				Name:      name,
				Content:   name + " " + m[1],
				LineStart: i + 1,
				LineEnd:   i + 1,
				Metadata: map[string]string{
					"dep_type": "poetry_lock",
					"version":  m[1],
				},
			})
			inPackage = false
			name = ""
		}
	}
	return chunks
}

func (c *DependencyCollector) collectPipfileLock(path string, content []byte) []DocChunk {
	var raw struct {
		Default map[string]struct {
			Version string `json:"version"`
		} `json:"default"`
	}

	if err := json.Unmarshal(content, &raw); err != nil {
		return nil
	}

	var chunks []DocChunk
	var names []string
	for name := range raw.Default {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		dep := raw.Default[name]
		if dep.Version == "" {
			continue
		}
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: chunkTypeDocDependency,
			Name:      name,
			Content:   name + " " + dep.Version,
			LineStart: 1,
			LineEnd:   1,
			Metadata: map[string]string{
				"dep_type": "pipenv_lock",
				"version":  dep.Version,
			},
		})
	}
	return chunks
}

var reqLine = regexp.MustCompile(`^([A-Za-z0-9_.-]+)\s*([><=!~]+)\s*([^\s,]+)`)
var pyDepNameRegex = regexp.MustCompile(`^([A-Za-z0-9_.-]+)\s*(.*)$`)

func (c *DependencyCollector) collectRequirementsTxt(path string, content []byte) []DocChunk {
	skip := func(line string) bool {
		line = strings.TrimSpace(line)
		return line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-")
	}
	rule := LineRule{
		Name:      "requirements",
		Match:     reqLine,
		ChunkType: chunkTypeDocDependency,
		Build: func(path string, line int, sub []string) (DocChunk, bool) {
			return DocChunk{
				Source:    path,
				ChunkType: chunkTypeDocDependency,
				Name:      sub[1],
				Content:   sub[1] + " " + sub[2] + " " + sub[3],
				LineStart: line,
				LineEnd:   line,
				Metadata: map[string]string{
					"dep_type": "requirements",
					"version":  sub[2] + " " + sub[3],
				},
			}, true
		},
	}
	return collectLineChunks(path, content, skip, rule)
}

func (c *DependencyCollector) collectGemfile(path string, content []byte) []DocChunk {
	skip := func(line string) bool {
		line = strings.TrimSpace(line)
		return line == "" || strings.HasPrefix(line, "#")
	}
	rule := LineRule{
		Name:      "gemfile",
		Match:     gemfileRegex,
		ChunkType: chunkTypeDocDependency,
		Build: func(path string, line int, sub []string) (DocChunk, bool) {
			content := sub[1]
			if len(sub) > 2 && sub[2] != "" {
				content += " " + sub[2]
			}
			version := sub[2]
			return DocChunk{
				Source:    path,
				ChunkType: chunkTypeDocDependency,
				Name:      sub[1],
				Content:   content,
				LineStart: line,
				LineEnd:   line,
				Metadata: map[string]string{
					"dep_type": "gem",
					"version":  version,
				},
			}, true
		},
	}
	return collectLineChunks(path, content, skip, rule)
}

func (c *DependencyCollector) collectGradle(path string, content []byte) []DocChunk {
	skip := func(line string) bool {
		line = strings.TrimSpace(line)
		return line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//")
	}
	rule := LineRule{
		Name:      "gradle",
		Match:     gradleRegex,
		ChunkType: chunkTypeDocDependency,
		Build: func(path string, line int, sub []string) (DocChunk, bool) {
			coord := sub[2]
			if !strings.Contains(coord, ":") {
				return DocChunk{}, false
			}
			return DocChunk{
				Source:    path,
				ChunkType: chunkTypeDocDependency,
				Name:      coord,
				Content:   coord,
				LineStart: line,
				LineEnd:   line,
				Metadata: map[string]string{
					"dep_type":    "gradle_dep",
					"config_type": sub[1],
				},
			}, true
		},
	}
	return collectLineChunks(path, content, skip, rule)
}
