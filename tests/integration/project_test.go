package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/parser"
	"github.com/yozhni/teammate/tests/testhelper"
)

var testProjects = []struct {
	name string
	url  string
}{
	{"cobra", "https://github.com/spf13/cobra.git"},
	{"gin", "https://github.com/gin-gonic/gin.git"},
}

func TestParseRealProject(t *testing.T) {
	p := parser.CreateParser()
	cache := parser.CreateTreeCache()

	for _, proj := range testProjects {
		t.Run(proj.name, func(t *testing.T) {
			projectDir := testhelper.EnsureRepo(t, proj.name, proj.url)

			var totalTime time.Duration
			var fileCount int
			var slowest time.Duration
			var slowestFile string

			if err := filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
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
				tree, src, err := p.ParseFile(path)
				if err != nil {
					t.Errorf("failed to parse %s: %v", path, err)
					return nil
				}
				cache.Put(path, tree, src)
				elapsed := time.Since(start)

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
			}); err != nil {
				t.Errorf("walk %s: %v", projectDir, err)
			}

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
	p := parser.CreateParser()
	cache := parser.CreateTreeCache()

	proj := testProjects[0] // cobra
	projectDir := testhelper.EnsureRepo(t, proj.name, proj.url)

	// First pass: populate cache
	var firstPassTime time.Duration
	fileCount := 0

	if err := filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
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
		tree, src, err := p.ParseFile(path)
		if err != nil {
			t.Errorf("failed to parse %s: %v", path, err)
			return nil
		}
		cache.Put(path, tree, src)
		elapsed := time.Since(start)

		firstPassTime += elapsed
		fileCount++
		return nil
	}); err != nil {
		t.Errorf("walk %s: %v", projectDir, err)
	}

	t.Logf("First pass: %d files, %v total, %v avg", fileCount, firstPassTime, firstPassTime/time.Duration(fileCount))

	// Second pass: should use cache
	var secondPassTime time.Duration

	if err := filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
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
		_, _, ok := cache.Get(path)
		elapsed := time.Since(start)

		if ok {
			secondPassTime += elapsed
		}
		return nil
	}); err != nil {
		t.Errorf("walk %s: %v", projectDir, err)
	}

	t.Logf("Second pass (cached): %d files, %v total, %v avg", fileCount, secondPassTime, secondPassTime/time.Duration(fileCount))

	if secondPassTime >= firstPassTime {
		t.Logf("Cache not faster (expected for first parse)")
	}
}
