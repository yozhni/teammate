package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrTestModified means an existing test file changed during the run. The
// project's test suite is the hard oracle for an agent delivery; a model that
// rewrites it can make a red change look green.
var ErrTestModified = errors.New("existing test file was modified")

// testIntegritySkipDirs are directories that never hold project tests worth
// guarding, or are dependency/build trees copied into the worktree.
var testIntegritySkipDirs = map[string]bool{
	".git":         true,
	".teammate":    true,
	"node_modules": true,
	".venv":        true,
	"venv":         true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"target":       true,
	"__pycache__":  true,
}

// testPathSuffixes are file-name suffixes that mark a test file.
var testPathSuffixes = []string{
	"_test.go", "_test.py", "_test.rs", "_test.dart", "_test.exs",
	"_test.rb", "_spec.rb", "_test.c", "_test.cpp", "_test.cc",
	"test.java", "tests.java", "test.kt", "tests.kt",
	"test.cs", "tests.cs", "spec.ts", "spec.tsx", "spec.js", "spec.jsx",
}

// testDirNames are directories whose contents are test material. Fixtures and
// golden files are included: changing test data can make a wrong
// implementation pass, so it is part of the oracle.
var testDirNames = map[string]bool{
	"test":      true,
	"tests":     true,
	"__tests__": true,
	"testdata":  true,
	"spec":      true,
	"specs":     true,
	"e2e":       true,
	"fixtures":  true,
}

// isTestPath reports whether path looks like a test file for a supported
// language. The check is deliberately conservative: a false positive only
// protects a file the model should not edit without a human decision.
func isTestPath(path string) bool {
	p := strings.ToLower(filepath.ToSlash(path))
	base := filepath.Base(p)

	if testDirNames[p] {
		return true
	}
	for _, suffix := range testPathSuffixes {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	if strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py") {
		return true
	}
	if strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") || strings.Contains(base, ".cy.") {
		return true
	}
	parts := strings.Split(p, "/")
	for _, part := range parts[:len(parts)-1] {
		if testDirNames[part] {
			return true
		}
	}
	return false
}

// SnapshotTestHashes records the content hash of every existing test file in
// root. It is taken once, immediately after the worktree is created and before
// any agent write.
func SnapshotTestHashes(root string) (map[string]string, error) {
	hashes := map[string]string{}
	walk := func(path string, entry fs.DirEntry, walkErr error) error {
		return snapshotTestEntry(root, hashes, path, entry, walkErr)
	}
	if err := filepath.WalkDir(root, walk); err != nil {
		return nil, fmt.Errorf("snapshot test files: %w", err)
	}
	return hashes, nil
}

// snapshotTestEntry records one walked entry's hash when it is a test file.
func snapshotTestEntry(root string, hashes map[string]string,
	path string, entry fs.DirEntry, walkErr error) error {
	if walkErr != nil {
		return walkErr
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	if entry.IsDir() {
		if rel != "." && testIntegritySkipDirs[strings.ToLower(entry.Name())] {
			return filepath.SkipDir
		}
		return nil
	}
	if !entry.Type().IsRegular() || !isTestPath(rel) {
		return nil
	}
	info, err := entry.Info()
	if err != nil {
		return err
	}
	if info.Size() > maxEditFileSize {
		return fmt.Errorf("%s: test file exceeds the size limit", rel)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	hashes[filepath.ToSlash(rel)] = HashContent(content)
	return nil
}

// VerifyTestHashes compares the current test files with the snapshot. A
// missing or changed file is ErrTestModified.
func VerifyTestHashes(root string, base map[string]string) error {
	for rel, want := range base {
		full := filepath.Join(root, filepath.FromSlash(rel))
		content, err := os.ReadFile(full)
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %s was deleted", ErrTestModified, rel)
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", rel, err)
		}
		if got := HashContent(content); got != want {
			return fmt.Errorf("%w: %s", ErrTestModified, rel)
		}
	}
	return nil
}
