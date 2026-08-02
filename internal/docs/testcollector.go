package docs

import (
	"regexp"
	"strings"
)

func init() {
	Register(&TestCollector{})
}

// TestCollector maps test functions to source functions and extracts
// test metadata for staleness detection.
type TestCollector struct{}

// Name returns the collector identifier for test files.
func (c *TestCollector) Name() string { return "test" }

// Extensions returns the file extensions handled by the test collector.
func (c *TestCollector) Extensions() []string {
	return []string{"_test.go", "_test.py", ".test.js", ".test.ts", "Test.java"}
}

var (
	goTestFuncRegex     = regexp.MustCompile(`^func\s+(Test\w+)\s*\(`)
	pythonTestFuncRegex = regexp.MustCompile(`^(?:def\s+)?(test_\w+)\s*\(`)
	jsTestFuncRegex     = regexp.MustCompile(`(?:it|test|describe)\s*\(\s*['"` + "`" + `]([^'"` + "`" + `]+)['"` + "`" + `]`)
	javaTestFuncRegex   = regexp.MustCompile(`@(?:Test|TestFactory|ParameterizedTest).*?\n\s*(?:public\s+)?void\s+(\w+)`)
)

// Collect extracts test function mappings and metadata from test files.
func (c *TestCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	text := string(content)
	lines := strings.Split(text, "\n")
	var chunks []DocChunk

	switch {
	case strings.HasSuffix(path, "_test.go"):
		chunks = c.collectGoTests(path, lines)
	case strings.HasSuffix(path, "_test.py") || strings.Contains(path, "test_"):
		chunks = c.collectPythonTests(path, lines)
	case strings.HasSuffix(path, ".test.js") || strings.HasSuffix(path, ".test.ts"):
		chunks = c.collectJSTests(path, lines)
	case strings.HasSuffix(path, "Test.java"):
		chunks = c.collectJavaTests(path, text)
	}

	return chunks, nil
}

func (c *TestCollector) collectGoTests(path string, lines []string) []DocChunk {
	var chunks []DocChunk

	for i, line := range lines {
		if m := goTestFuncRegex.FindStringSubmatch(line); m != nil {
			testName := m[1]
			// Derive source function name: TestParseFile -> ParseFile
			sourceName := strings.TrimPrefix(testName, "Test")

			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_test_map",
				Name:      testName,
				Content:   testName + " tests " + sourceName,
				LineStart: i + 1,
				LineEnd:   i + 1,
				Metadata: map[string]string{
					"test_name":   testName,
					"source_name": sourceName,
					"language":    "go",
				},
			})
		}
	}

	return chunks
}

func (c *TestCollector) collectPythonTests(path string, lines []string) []DocChunk {
	var chunks []DocChunk

	for i, line := range lines {
		if m := pythonTestFuncRegex.FindStringSubmatch(line); m != nil {
			testName := m[1]
			// Derive source: test_parse_file -> parse_file
			sourceName := strings.TrimPrefix(testName, "test_")

			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_test_map",
				Name:      testName,
				Content:   testName + " tests " + sourceName,
				LineStart: i + 1,
				LineEnd:   i + 1,
				Metadata: map[string]string{
					"test_name":   testName,
					"source_name": sourceName,
					"language":    "python",
				},
			})
		}
	}

	return chunks
}

func (c *TestCollector) collectJSTests(path string, lines []string) []DocChunk {
	var chunks []DocChunk

	for i, line := range lines {
		if m := jsTestFuncRegex.FindStringSubmatch(line); m != nil {
			testName := m[1]
			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_test_map",
				Name:      testName,
				Content:   testName,
				LineStart: i + 1,
				LineEnd:   i + 1,
				Metadata: map[string]string{
					"test_name": testName,
					"language":  "javascript",
				},
			})
		}
	}

	return chunks
}

func (c *TestCollector) collectJavaTests(path, text string) []DocChunk {
	chunks := make([]DocChunk, 0, 4)

	// Find test methods with @Test annotation
	for _, match := range javaTestFuncRegex.FindAllStringSubmatchIndex(text, -1) {
		testName := text[match[2]:match[3]]
		startLine := strings.Count(text[:match[0]], "\n") + 1

		// Derive source: testParseFile -> ParseFile
		sourceName := ""
		if strings.HasPrefix(testName, "test") && len(testName) > 4 {
			sourceName = strings.ToUpper(testName[4:5]) + testName[5:]
		}

		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: "doc_test_map",
			Name:      testName,
			Content:   testName + " tests " + sourceName,
			LineStart: startLine,
			LineEnd:   startLine,
			Metadata: map[string]string{
				"test_name":   testName,
				"source_name": sourceName,
				"language":    "java",
			},
		})
	}

	return chunks
}
