package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// runStatusJSON executes `teammate status <root> --json` with the working
// directory set to root, the way the editor spawns it.
func runStatusJSON(t *testing.T, root string) statusReport {
	t.Helper()

	previousConfig := cfgFile
	cfgFile = ""
	t.Cleanup(func() { cfgFile = previousConfig })

	previousDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() {
		if chdirErr := os.Chdir(previousDir); chdirErr != nil {
			t.Fatalf("restore cwd: %v", chdirErr)
		}
	})

	cmd := createStatusCmd()
	out := &bytes.Buffer{}
	cmd.SetOut(out)
	cmd.SetErr(out)
	cmd.SetArgs([]string{root, "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("status --json: %v\n%s", err, out.String())
	}

	var report statusReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decode report: %v\n%s", err, out.String())
	}
	return report
}

func TestStatusJSON_MissingIndex(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	report := runStatusJSON(t, root)

	if report.Index.Exists {
		t.Error("Exists = true for a tree without an index")
	}
	if report.Index.Stale {
		t.Error("Stale = true for a missing index")
	}
	if report.Index.SourceFiles != 1 {
		t.Errorf("SourceFiles = %d, want 1", report.Index.SourceFiles)
	}
	if want := filepath.Join(root, ".teammate", "index"); report.Index.IndexPath != want {
		t.Errorf("IndexPath = %q, want %q", report.Index.IndexPath, want)
	}
}

func TestStatusJSON_StaleIndex(t *testing.T) {
	root := t.TempDir()
	indexDir := filepath.Join(root, ".teammate", "index")
	if err := os.MkdirAll(indexDir, 0o755); err != nil {
		t.Fatal(err)
	}

	base := time.Now().Add(-3 * time.Hour).Truncate(time.Second)
	if err := os.WriteFile(filepath.Join(indexDir, "vector"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(indexDir, "vector"), base, base); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	newer := base.Add(time.Hour)
	if err := os.Chtimes(filepath.Join(root, "main.go"), newer, newer); err != nil {
		t.Fatal(err)
	}

	report := runStatusJSON(t, root)

	if !report.Index.Exists {
		t.Fatal("Exists = false for a present index")
	}
	if !report.Index.Stale {
		t.Error("Stale = false for a source newer than the index")
	}
	if !report.Index.IndexedAt.Equal(base) {
		t.Errorf("IndexedAt = %s, want %s", report.Index.IndexedAt, base)
	}
	if !report.Index.NewestSrc.Equal(newer) {
		t.Errorf("NewestSrc = %s, want %s", report.Index.NewestSrc, newer)
	}
}

func TestStatusJSON_FreshIndex(t *testing.T) {
	root := t.TempDir()
	indexDir := filepath.Join(root, ".teammate", "index")
	if err := os.MkdirAll(indexDir, 0o755); err != nil {
		t.Fatal(err)
	}

	base := time.Now().Add(-3 * time.Hour).Truncate(time.Second)
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(root, "main.go"), base, base); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(indexDir, "vector"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	newer := base.Add(time.Hour)
	if err := os.Chtimes(filepath.Join(indexDir, "vector"), newer, newer); err != nil {
		t.Fatal(err)
	}

	report := runStatusJSON(t, root)

	if !report.Index.Exists || report.Index.Stale {
		t.Errorf("Exists = %v, Stale = %v; want true, false", report.Index.Exists, report.Index.Stale)
	}
}
