package agent

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestIsTestPath checks the conservative test-file classifier.
func TestIsTestPath(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"calc/calc_test.go", true},
		{"pkg/test_service.py", true},
		{"pkg/service_test.py", true},
		{"src/app.test.ts", true},
		{"src/app.spec.jsx", true},
		{"src/AppTest.java", true},
		{"tests/integration/flow.go", true},
		{"src/__tests__/app.js", true},
		{"e2e/login.spec.ts", true},
		{"spec/models/user_spec.rb", true},
		{"internal/testdata/golden.json", true},
		{"fixtures/data.json", true},
		{"src/button.cy.ts", true},
		{"cdk/test/handler.go", true},
		{"latest.go", false},
		{"contest.md", false},
		{"src/app.ts", false},
		{"src/specification.go", false},
		{"README.md", false},
	}
	for _, test := range tests {
		if got := isTestPath(test.path); got != test.want {
			t.Errorf("isTestPath(%q) = %v, want %v", test.path, got, test.want)
		}
	}
}

// TestSnapshotAndVerifyTestHashes verifies changes to tests are detected and
// changes to source are ignored.
func TestSnapshotAndVerifyTestHashes(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "calc/calc_test.go", "package calc\n")
	writeFixture(t, root, "calc/calc.go", "package calc\n")
	writeFixture(t, root, "node_modules/pkg/index.test.js", "test\n")

	base, err := SnapshotTestHashes(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := base["calc/calc_test.go"]; !ok {
		t.Fatalf("test file missing from snapshot: %v", base)
	}
	if _, ok := base["node_modules/pkg/index.test.js"]; ok {
		t.Fatalf("dependency test should be skipped: %v", base)
	}
	if err := VerifyTestHashes(root, base); err != nil {
		t.Fatalf("unchanged tree: %v", err)
	}

	writeFixture(t, root, "calc/calc.go", "package calc\n\nfunc F() {}\n")
	if err := VerifyTestHashes(root, base); err != nil {
		t.Fatalf("source change should not fail: %v", err)
	}

	writeFixture(t, root, "calc/calc_test.go", "package calc\n\n// weakened\n")
	if err := VerifyTestHashes(root, base); !errors.Is(err, ErrTestModified) {
		t.Fatalf("error = %v, want ErrTestModified", err)
	}
}

// TestVerifyTestHashesDeleted detects a removed test file.
func TestVerifyTestHashesDeleted(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "pkg/app_test.go", "package pkg\n")
	base, err := SnapshotTestHashes(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "pkg", "app_test.go")); err != nil {
		t.Fatal(err)
	}
	if err := VerifyTestHashes(root, base); !errors.Is(err, ErrTestModified) {
		t.Fatalf("error = %v, want ErrTestModified", err)
	}
}
