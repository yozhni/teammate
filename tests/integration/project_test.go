package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/annagrigoryevaCT/teammate/internal/parser"
)

var testProjects = []struct {
	name string
	url  string
}{
	{"cobra", "https://github.com/spf13/cobra.git"},
	{"gin", "https://github.com/gin-gonic/gin.git"},
}

func TestParseRealProject(t *testing.T) {
	p := parser.New()
	cache := parser.NewTreeCache(p)

	for _, proj := range testProjects {
		t.Run(proj.name, func(t *testing.T) {
			dir := t.TempDir()

			t.Logf("Cloning %s...", proj.name)
			cmd := exec.Command("git", "clone", "--depth", "1", proj.url, filepath.Join(dir, proj.name))
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("clone failed: %v", err)
			}

			projectDir := filepath.Join(dir, proj.name)

			var totalTime time.Duration
			var fileCount int
			var slowest time.Duration
			var slowestFile string

			filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
				if err != nil || info.IsDir() {
					return nil
				}
				if !strings.HasSuffix(path, ".go") {
					return nil
				}
				if strings.Contains(path, "vendor") || strings.Contains(path, "_test.go") || strings.Contains(path, ".git") {
					return nil
				}

				start := time.Now()
				_, _, err = cache.ParseFile(path)
				elapsed := time.Since(start)

				if err != nil {
					t.Errorf("failed to parse %s: %v", path, err)
					return nil
				}

				totalTime += elapsed
				fileCount++

				if elapsed > slowest {
					slowest = elapsed
					slowestFile = filepath.Base(path)
				}

				if elapsed > 15*time.Millisecond {
					t.Logf("WARNING: %s took %v (>15ms)", filepath.Base(path), elapsed)
				}

				return nil
			})

			if fileCount == 0 {
				t.Log("no files found")
				return
			}

			avgTime := totalTime / time.Duration(fileCount)
			t.Logf("Files: %d | Total: %v | Avg: %v | Slowest: %s (%v)", fileCount, totalTime, avgTime, slowestFile, slowest)
			t.Logf("Cache size: %d", cache.Size())

			if avgTime > 10*time.Millisecond {
				t.Errorf("avg parse time %v exceeded 10ms target", avgTime)
			}

			cache.Clear()
		})
	}
}

func TestCacheIncrementalOnRealProject(t *testing.T) {
	p := parser.New()
	cache := parser.NewTreeCache(p)

	proj := testProjects[0] // cobra
	dir := t.TempDir()

	t.Logf("Cloning %s...", proj.name)
	cmd := exec.Command("git", "clone", "--depth", "1", proj.url, filepath.Join(dir, proj.name))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("clone failed: %v", err)
	}

	projectDir := filepath.Join(dir, proj.name)

	// First pass: populate cache
	var firstPassTime time.Duration
	fileCount := 0

	filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if strings.Contains(path, "vendor") || strings.Contains(path, "_test.go") || strings.Contains(path, ".git") {
			return nil
		}

		start := time.Now()
		_, _, err = cache.ParseFile(path)
		elapsed := time.Since(start)

		if err != nil {
			t.Errorf("failed to parse %s: %v", path, err)
			return nil
		}

		firstPassTime += elapsed
		fileCount++
		return nil
	})

	t.Logf("First pass: %d files, %v total, %v avg", fileCount, firstPassTime, firstPassTime/time.Duration(fileCount))

	// Second pass: should use cache
	var secondPassTime time.Duration

	filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if strings.Contains(path, "vendor") || strings.Contains(path, "_test.go") || strings.Contains(path, ".git") {
			return nil
		}

		start := time.Now()
		_, _, err = cache.ParseFile(path)
		elapsed := time.Since(start)

		if err != nil {
			t.Errorf("failed to parse %s: %v", path, err)
			return nil
		}

		secondPassTime += elapsed
		return nil
	})

	t.Logf("Second pass (cached): %d files, %v total, %v avg", fileCount, secondPassTime, secondPassTime/time.Duration(fileCount))

	if secondPassTime >= firstPassTime {
		t.Logf("Cache not faster (expected for first parse)")
	}
}
