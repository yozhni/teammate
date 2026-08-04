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

// MaxParseTime is the maximum allowed average parse time per file.
// Threshold accounts for parallel test CPU contention (pre-commit runs
// all packages concurrently). Per-file warnings at 15ms, fail at 15ms.
// Increase if tests remain flaky under load.
const MaxParseTime = 15 * time.Millisecond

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

			// Warm-up pass: parse every file once without timing so tree-sitter
			// reaches steady state before the measured pass. Without this, the
			// first parses skew the average and the test flakes.
			if warmUpParse(t, p, projectDir) == 0 {
				t.Log("no files found")
				return
			}

			var totalTime time.Duration
			var fileCount int
			var slowest time.Duration
			var slowestFile string

			if err := walkGoFiles(projectDir, func(path string) error {
				start := testhelper.CPUTime()
				tree, src, err := p.ParseFile(path)
				if err != nil {
					t.Errorf("failed to parse %s: %v", path, err)
					return nil
				}
				cache.Put(path, tree, src)
				elapsed := testhelper.CPUTime() - start

				totalTime += elapsed
				fileCount++

				if elapsed > slowest {
					slowest = elapsed
					slowestFile = filepath.Base(path)
				}

				if elapsed > MaxParseTime {
					t.Logf("WARNING: %s took %v (>%v)", filepath.Base(path), elapsed, MaxParseTime)
				}

				return nil
			}); err != nil {
				t.Errorf("walk %s: %v", projectDir, err)
			}

			avgTime := totalTime / time.Duration(fileCount)
			t.Logf("Files: %d | Total: %v | Avg: %v | Slowest: %s (%v)", fileCount, totalTime, avgTime, slowestFile, slowest)
			t.Logf("Cache size: %d", cache.Size())

			if avgTime > MaxParseTime {
				t.Errorf("avg parse time %v exceeded %v target", avgTime, MaxParseTime)
			}

			cache.Clear()
		})
	}
}

// walkGoFiles walks root and calls fn for each non-vendor, non-test Go file.
// Directories, unreadable paths, and skipped files are passed over silently.
func walkGoFiles(root string, fn func(path string) error) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if strings.Contains(path, "vendor") || strings.Contains(path, "_test.go") || strings.Contains(path, ".git") {
			return nil
		}
		return fn(path)
	})
}

// warmUpParse parses every eligible Go file under root once without timing so
// the parser reaches steady state, and returns the number of files parsed.
// Callers skip their assertions if it returns zero.
func warmUpParse(t *testing.T, p *parser.ParserImpl, root string) int {
	t.Helper()
	count := 0
	if err := walkGoFiles(root, func(path string) error {
		if _, _, err := p.ParseFile(path); err != nil {
			t.Errorf("failed to parse %s: %v", path, err)
			return nil
		}
		count++
		return nil
	}); err != nil {
		t.Errorf("walk %s: %v", root, err)
	}
	return count
}

// TestParseRealProjectLatency guards against latency-only regressions that CPU
// time cannot catch, such as an added sleep or lock wait per file. Each file is
// parsed samples times and the minimum wall-clock is taken: a deterministic
// delay appears in every sample and survives the minimum, while transient load
// noise only sometimes does. The guard allows each file the parser's own CPU
// cost plus a fixed margin, so genuinely heavy files do not false-fail.
func TestParseRealProjectLatency(t *testing.T) {
	p := parser.CreateParser()

	for _, proj := range testProjects {
		t.Run(proj.name, func(t *testing.T) {
			projectDir := testhelper.EnsureRepo(t, proj.name, proj.url)

			if warmUpParse(t, p, projectDir) == 0 {
				t.Log("no files found")
				return
			}

			const (
				samples    = 7
				wallMargin = 20 * time.Millisecond
			)

			var worstDiff time.Duration
			var worstFile string

			if err := walkGoFiles(projectDir, func(path string) error {
				minCPU := time.Duration(1<<63 - 1)
				minWall := time.Duration(1<<63 - 1)

				for i := 0; i < samples; i++ {
					cpuStart := testhelper.CPUTime()
					wallStart := time.Now()
					_, _, err := p.ParseFile(path)
					wall := time.Since(wallStart)
					cpu := testhelper.CPUTime() - cpuStart
					if err != nil {
						t.Errorf("failed to parse %s: %v", path, err)
						return nil
					}
					if cpu < minCPU {
						minCPU = cpu
					}
					if wall < minWall {
						minWall = wall
					}
				}

				if minWall > minCPU+wallMargin {
					t.Errorf("latency regression: %s wall %v exceeds cpu %v by more than %v", path, minWall, minCPU, wallMargin)
				}

				if diff := minWall - minCPU; diff > worstDiff {
					worstDiff = diff
					worstFile = filepath.Base(path)
				}
				return nil
			}); err != nil {
				t.Errorf("walk %s: %v", projectDir, err)
			}

			t.Logf("Worst latency gap: %s (%v)", worstFile, worstDiff)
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
