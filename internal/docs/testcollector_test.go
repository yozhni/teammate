package docs

import (
	"testing"
)

func TestCollectPythonTests_WithDef(t *testing.T) {
	c := &TestCollector{}
	lines := []string{
		"def test_parse_file():",
		"    pass",
		"def test_extract_data():",
		"    pass",
	}

	chunks := c.collectPythonTests("test_app.py", lines)

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}

	if chunks[0].Name != "test_parse_file" {
		t.Errorf("expected name 'test_parse_file', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["source_name"] != "parse_file" {
		t.Errorf("expected source_name 'parse_file', got %q", chunks[0].Metadata["source_name"])
	}
	if chunks[0].Metadata["language"] != "python" {
		t.Errorf("expected language 'python', got %q", chunks[0].Metadata["language"])
	}
}

func TestCollectPythonTests_WithoutDef(t *testing.T) {
	c := &TestCollector{}
	lines := []string{
		"test_simple():",
		"    assert True",
	}

	chunks := c.collectPythonTests("test_app.py", lines)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "test_simple" {
		t.Errorf("expected name 'test_simple', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["source_name"] != "simple" {
		t.Errorf("expected source_name 'simple', got %q", chunks[0].Metadata["source_name"])
	}
}

func TestCollectPythonTests_NoTests(t *testing.T) {
	c := &TestCollector{}
	lines := []string{
		"import pytest",
		"class Foo:",
		"    pass",
	}

	chunks := c.collectPythonTests("app.py", lines)

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(chunks))
	}
}

func TestCollectJSTests_Mixed(t *testing.T) {
	c := &TestCollector{}
	lines := []string{
		"describe('User API', () => {",
		"  it('should fetch users', () => {",
		"    expect(true).toBe(true);",
		"  });",
		"});",
	}

	chunks := c.collectJSTests("test.js", lines)

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}

	// Check describe chunk
	describeFound := false
	for _, chunk := range chunks {
		if chunk.Name == "User API" {
			describeFound = true
			if chunk.Metadata["language"] != "javascript" {
				t.Errorf("expected language 'javascript', got %q", chunk.Metadata["language"])
			}
		}
	}
	if !describeFound {
		t.Error("expected describe chunk with name 'User API'")
	}
}

func TestCollectJSTests_DoubleQuotes(t *testing.T) {
	c := &TestCollector{}
	lines := []string{
		`test("login flow", () => {`,
		"  // assertions",
		"});",
	}

	chunks := c.collectJSTests("test.js", lines)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "login flow" {
		t.Errorf("expected name 'login flow', got %q", chunks[0].Name)
	}
}

func TestCollectJSTests_BacktickStrings(t *testing.T) {
	c := &TestCollector{}
	lines := []string{
		"it(`renders correctly`, () => {});",
	}

	chunks := c.collectJSTests("test.ts", lines)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "renders correctly" {
		t.Errorf("expected name 'renders correctly', got %q", chunks[0].Name)
	}
}

func TestCollectJavaTests_Standard(t *testing.T) {
	c := &TestCollector{}
	text := `import org.junit.Test;
public class UserTest {
  @Test
  public void testParseUser() {
  }
}`

	chunks := c.collectJavaTests("UserTest.java", text)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "testParseUser" {
		t.Errorf("expected name 'testParseUser', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["source_name"] != "ParseUser" {
		t.Errorf("expected source_name 'ParseUser', got %q", chunks[0].Metadata["source_name"])
	}
	if chunks[0].Metadata["language"] != "java" {
		t.Errorf("expected language 'java', got %q", chunks[0].Metadata["language"])
	}
}

func TestCollectJavaTests_TestFactory(t *testing.T) {
	c := &TestCollector{}
	text := `@TestFactory
public void testGenerateData() {
}`

	chunks := c.collectJavaTests("Test.java", text)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "testGenerateData" {
		t.Errorf("expected name 'testGenerateData', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["source_name"] != "GenerateData" {
		t.Errorf("expected source_name 'GenerateData', got %q", chunks[0].Metadata["source_name"])
	}
}

func TestCollectJavaTests_NoAnnotation(t *testing.T) {
	c := &TestCollector{}
	text := `public void testSomething() {
}`

	chunks := c.collectJavaTests("Test.java", text)

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(chunks))
	}
}
