package agent

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/config"
)

// editFixture builds a worktree with one tracked file and a snapshot store.
type editFixture struct {
	root      string
	guard     *EditGuard
	applier   *EditApplier
	snapshots *SnapshotStore
}

func newEditFixture(t *testing.T, permission string) *editFixture {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	guard, err := NewEditGuard(root, permission, 1024)
	if err != nil {
		t.Fatal(err)
	}
	snapshots, err := NewSnapshotStore(root)
	if err != nil {
		t.Fatal(err)
	}
	applier, err := NewEditApplier(guard, snapshots)
	if err != nil {
		t.Fatal(err)
	}
	return &editFixture{root: root, guard: guard, applier: applier, snapshots: snapshots}
}

// TestEditGuard_Resolve covers traversal, protected paths and symlink escapes.
func TestEditGuard_Resolve(t *testing.T) {
	fx := newEditFixture(t, config.EditsAllow)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(fx.root, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(fx.root, "secret-link")); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		path   string
		want   error
		anyErr bool
	}{
		{"relative", "pkg/a.go", nil, false},
		{"nested", "a/b/c.go", nil, false},
		{"traversal", "../a.go", nil, true},
		{"absolute", "/etc/passwd", nil, true},
		{"git", ".git/config", ErrProtectedPath, true},
		{"teammate", ".teammate/edits/x", ErrProtectedPath, true},
		{"config", "config.yaml", ErrProtectedPath, true},
		{"env", ".env", ErrProtectedPath, true},
		{"symlink dir", "escape/secret", ErrOutsideProject, true},
		{"symlink file", "secret-link", ErrOutsideProject, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := fx.guard.Resolve(tt.path)
			switch {
			case tt.anyErr && err == nil:
				t.Fatal("expected an error")
			case !tt.anyErr && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.want != nil && !errors.Is(err, tt.want):
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

// TestEditGuard_RequireWrite verifies the three permission modes.
func TestEditGuard_RequireWrite(t *testing.T) {
	tests := []struct {
		permission string
		wantErr    bool
	}{
		{config.EditsAllow, false},
		{config.EditsAsk, true},
		{config.EditsDeny, true},
	}
	for _, tt := range tests {
		t.Run(tt.permission, func(t *testing.T) {
			fx := newEditFixture(t, tt.permission)
			err := fx.guard.RequireWrite()
			if tt.wantErr && !errors.Is(err, ErrEditsDenied) {
				t.Fatalf("error = %v, want ErrEditsDenied", err)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// TestEditGuard_CheckContent rejects binary content and oversized content.
func TestEditGuard_CheckContent(t *testing.T) {
	fx := newEditFixture(t, config.EditsAllow)
	if err := fx.guard.CheckContent([]byte("ok\n")); err != nil {
		t.Fatalf("text rejected: %v", err)
	}
	if err := fx.guard.CheckContent([]byte{0x00, 0x01}); !errors.Is(err, ErrBinaryFile) {
		t.Fatalf("binary error = %v, want ErrBinaryFile", err)
	}
	if err := fx.guard.CheckContent(make([]byte, 2048)); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("oversize error = %v, want ErrFileTooLarge", err)
	}
}

// TestEditApplier_CreateAndRestore verifies a new file is written and removed
// again by restoring its snapshot.
func TestEditApplier_CreateAndRestore(t *testing.T) {
	fx := newEditFixture(t, config.EditsAllow)
	result, err := fx.applier.Apply(EditRequest{
		Path:    "new.go",
		Content: []byte("package main\n"),
		Create:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Created || result.SnapshotID == "" {
		t.Fatalf("result = %+v", result)
	}
	data, err := os.ReadFile(filepath.Join(fx.root, "new.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "package main\n" {
		t.Fatalf("content = %q", data)
	}

	if err := fx.snapshots.Restore(result.SnapshotID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(fx.root, "new.go")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new file still exists after restore: %v", err)
	}
}

// TestEditApplier_UpdateAndRestore verifies stale hashes are refused and a
// correct hash writes the new bytes while the snapshot restores the old ones.
func TestEditApplier_UpdateAndRestore(t *testing.T) {
	fx := newEditFixture(t, config.EditsAllow)
	old := []byte("package main\n")
	oldHash := HashContent(old)

	_, err := fx.applier.Apply(EditRequest{
		Path:         "main.go",
		Content:      []byte("package changed\n"),
		ExpectedHash: "wrong",
	})
	if !errors.Is(err, ErrStaleContent) {
		t.Fatalf("stale error = %v, want ErrStaleContent", err)
	}
	if data, readErr := os.ReadFile(filepath.Join(fx.root, "main.go")); readErr != nil || string(data) != string(old) {
		t.Fatalf("file changed after refused write: %q, %v", data, readErr)
	}

	result, err := fx.applier.Apply(EditRequest{
		Path:         "main.go",
		Content:      []byte("package changed\n"),
		ExpectedHash: oldHash,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Created {
		t.Fatal("update reported as create")
	}
	if err := fx.snapshots.Restore(result.SnapshotID); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(fx.root, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(old) {
		t.Fatalf("restored content = %q, want %q", data, old)
	}
}

// TestEditApplier_RefusesUnsafeRequests verifies permission, traversal and
// content checks all stop before any byte is written.
func TestEditApplier_RefusesUnsafeRequests(t *testing.T) {
	tests := []struct {
		name       string
		permission string
		req        EditRequest
		want       error
	}{
		{
			name:       "denied",
			permission: config.EditsAsk,
			req:        EditRequest{Path: "x.go", Content: []byte("x"), Create: true},
			want:       ErrEditsDenied,
		},
		{
			name:       "outside",
			permission: config.EditsAllow,
			req:        EditRequest{Path: "../x.go", Content: []byte("x"), Create: true},
			want:       ErrOutsideProject,
		},
		{
			name:       "binary",
			permission: config.EditsAllow,
			req:        EditRequest{Path: "x.go", Content: []byte{0}, Create: true},
			want:       ErrBinaryFile,
		},
		{
			name:       "create exists",
			permission: config.EditsAllow,
			req:        EditRequest{Path: "main.go", Content: []byte("x"), Create: true},
			want:       nil,
		},
		{
			name:       "missing hash",
			permission: config.EditsAllow,
			req:        EditRequest{Path: "main.go", Content: []byte("x")},
			want:       nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newEditFixture(t, tt.permission)
			_, err := fx.applier.Apply(tt.req)
			if tt.want != nil {
				if !errors.Is(err, tt.want) {
					t.Fatalf("error = %v, want %v", err, tt.want)
				}
				return
			}
			if err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

// TestSnapshotStore_List verifies manifests are returned newest first.
func TestSnapshotStore_List(t *testing.T) {
	fx := newEditFixture(t, config.EditsAllow)
	first, err := fx.snapshots.Create([]SnapshotInput{{Path: "main.go", Content: []byte("a"), Mode: 0o644, Existed: true}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := fx.snapshots.Create([]SnapshotInput{{Path: "other.go", Content: nil, Existed: false}})
	if err != nil {
		t.Fatal(err)
	}

	list, err := fx.snapshots.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("list length = %d, want 2", len(list))
	}
	if list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("order = %q, %q; want %q, %q", list[0].ID, list[1].ID, second.ID, first.ID)
	}
}

// TestSnapshotStore_RestoreRejectsTraversal verifies a crafted manifest cannot
// write outside the worktree.
func TestSnapshotStore_RestoreRejectsTraversal(t *testing.T) {
	fx := newEditFixture(t, config.EditsAllow)
	id := "20260101T000000.000000000-000001"
	dir := filepath.Join(fx.root, ".teammate", "edits", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"` + id + `","created_at":"2026-01-01T00:00:00Z","files":[{"path":"../escape.go","existed":false}]}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fx.snapshots.Restore(id); err == nil {
		t.Fatal("expected traversal to be refused")
	}
}

// TestSnapshotStore_RestoreRefusesOtherRoot verifies a snapshot from one
// checkout cannot be restored into another, where the same relative paths name
// different user files.
func TestSnapshotStore_RestoreRefusesOtherRoot(t *testing.T) {
	source := newEditFixture(t, config.EditsAllow)
	snapshot, err := source.snapshots.Create([]SnapshotInput{{
		Path: "main.go", Content: []byte("old\n"), Mode: 0o644, Existed: true,
	}})
	if err != nil {
		t.Fatal(err)
	}

	target := newEditFixture(t, config.EditsAllow)
	if err := os.WriteFile(filepath.Join(target.root, "main.go"), []byte("user work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(source.root, ".teammate", "edits", snapshot.ID, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	targetManifest := filepath.Join(target.root, ".teammate", "edits", snapshot.ID, "manifest.json")
	if err := os.MkdirAll(filepath.Dir(targetManifest), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetManifest, manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(filepath.Join(source.root, ".teammate", "edits", snapshot.ID, "files", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	targetPayload := filepath.Join(target.root, ".teammate", "edits", snapshot.ID, "files", "main.go")
	if err := os.MkdirAll(filepath.Dir(targetPayload), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetPayload, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	err = target.snapshots.Restore(snapshot.ID)
	if !errors.Is(err, ErrSnapshotRoot) {
		t.Fatalf("error = %v, want ErrSnapshotRoot", err)
	}
	got, readErr := os.ReadFile(filepath.Join(target.root, "main.go"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != "user work\n" {
		t.Fatalf("target file changed: %q", got)
	}
}

// TestReadLimited verifies the size rule runs before the read.
func TestReadLimited(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(path, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLimited(path, 4); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("oversized error = %v, want ErrFileTooLarge", err)
	}
	data, err := readLimited(path, 10)
	if err != nil || string(data) != "0123456789" {
		t.Fatalf("read = %q, %v", data, err)
	}
}

// TestApplyUnifiedDiff covers replacements, insertions, deletions and multiple
// hunks.
func TestApplyUnifiedDiff(t *testing.T) {
	tests := []struct {
		name  string
		old   string
		patch string
		want  string
	}{
		{
			name: "replace",
			old:  "alpha\nbeta\ngamma\n",
			patch: `--- a/file
+++ b/file
@@ -2,1 +2,1 @@
-beta
+BETA
`,
			want: "alpha\nBETA\ngamma\n",
		},
		{
			name: "insert",
			old:  "alpha\nbeta\n",
			patch: `@@ -1,0 +2,1 @@
+new
`,
			want: "alpha\nnew\nbeta\n",
		},
		{
			name: "delete",
			old:  "alpha\nbeta\n",
			patch: `@@ -1,2 +1,1 @@
 alpha
-beta
`,
			want: "alpha\n",
		},
		{
			name: "multiple hunks",
			old:  "a\nb\nc\nd\n",
			patch: `@@ -1,1 +1,1 @@
-a
+A
@@ -4,1 +4,1 @@
-d
+D
`,
			want: "A\nb\nc\nD\n",
		},
		{
			name: "content starting with dashes",
			old:  "---old\nkeep\n",
			patch: `@@ -1,1 +1,1 @@
----old
+new
`,
			want: "new\nkeep\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := applyUnifiedDiff([]byte(tt.old), tt.patch)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// TestApplyUnifiedDiff_Errors verifies malformed and mismatched patches fail
// without producing output.
func TestApplyUnifiedDiff_Errors(t *testing.T) {
	tests := []struct {
		name  string
		old   string
		patch string
		want  string
	}{
		{"no hunk", "a\n", "not a patch\n", "no hunks"},
		{"context mismatch", "a\n", "@@ -1,1 +1,1 @@\n-b\n+c\n", "does not match"},
		{"count mismatch", "a\n", "@@ -1,1 +1,2 @@\n-a\n+b\n", "counts do not match"},
		{"header", "a\n", "@@ bad @@\n-a\n+b\n", "invalid hunk header"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := applyUnifiedDiff([]byte(tt.old), tt.patch)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

// TestEditApplier_ApplyPatch verifies a patch is applied through the same
// guard, snapshot and stale-hash path as a whole-file write.
func TestEditApplier_ApplyPatch(t *testing.T) {
	fx := newEditFixture(t, config.EditsAllow)
	old, err := os.ReadFile(filepath.Join(fx.root, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := fx.applier.ApplyPatch(PatchRequest{
		Path: "main.go",
		Patch: `@@ -1,1 +1,1 @@
-package main
+package changed
`,
		ExpectedHash: HashContent(old),
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(fx.root, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "package changed\n" {
		t.Fatalf("content = %q", data)
	}
	if err := fx.snapshots.Restore(result.SnapshotID); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(filepath.Join(fx.root, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != string(old) {
		t.Fatalf("restored = %q, want %q", restored, old)
	}
}
