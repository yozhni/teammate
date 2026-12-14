package agent

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// Edit errors are compared with errors.Is so the tool layer can turn each one
// into a corrective message without matching strings.
var (
	// ErrEditsDenied means the current permission does not allow a write.
	ErrEditsDenied = errors.New("edits are not permitted")
	// ErrOutsideProject means the resolved path leaves the worktree root.
	ErrOutsideProject = errors.New("path is outside the worktree")
	// ErrProtectedPath means the path is repository metadata, not source.
	ErrProtectedPath = errors.New("path is protected")
	// ErrStaleContent means the file changed after the agent read it.
	ErrStaleContent = errors.New("file changed since it was read")
	// ErrFileTooLarge means the content exceeds the configured limit.
	ErrFileTooLarge = errors.New("file exceeds the size limit")
	// ErrBinaryFile means the content is not text.
	ErrBinaryFile = errors.New("file appears to be binary")
	// ErrSnapshotRoot means a snapshot was created in a different worktree.
	ErrSnapshotRoot = errors.New("snapshot belongs to another worktree")
)

// maxEditFileSize is the fallback limit when the caller passes zero.
const maxEditFileSize = 50 * 1024 * 1024

// protectedDirs are repository directories an edit may never touch.
var protectedDirs = map[string]bool{
	".git":      true,
	".teammate": true,
}

// EditGuard resolves a model-supplied path inside the worktree and enforces
// the permission, size and protected-path rules.
type EditGuard struct {
	root       string
	permission string
	maxSize    int
}

// NewEditGuard creates a guard for root. permission is the normalised
// config.AgentConfig.Edits value; maxSize <= 0 uses maxEditFileSize.
func NewEditGuard(root, permission string, maxSize int) (*EditGuard, error) {
	if root == "" {
		return nil, fmt.Errorf("worktree root is empty")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("worktree root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("worktree root is not a directory")
	}
	if permission == "" {
		permission = config.EditsAsk
	}
	switch permission {
	case config.EditsAsk, config.EditsAllow, config.EditsDeny:
	default:
		return nil, fmt.Errorf("unknown edit permission %q", permission)
	}
	if maxSize <= 0 {
		maxSize = maxEditFileSize
	}
	return &EditGuard{root: root, permission: permission, maxSize: maxSize}, nil
}

// Permission returns the guard's normalised permission.
func (g *EditGuard) Permission() string { return g.permission }

// RequireWrite returns a corrective error unless writes are allowed.
func (g *EditGuard) RequireWrite() error {
	switch g.permission {
	case config.EditsAllow:
		return nil
	case config.EditsDeny:
		return fmt.Errorf("%w: agent.edits is deny", ErrEditsDenied)
	default:
		return fmt.Errorf("%w: pass --allow-edits or confirm the workspace prompt", ErrEditsDenied)
	}
}

// Resolve validates a model path and returns its cleaned relative and absolute
// forms. It rejects traversal, protected directories and symlink escapes.
func (g *EditGuard) Resolve(path string) (string, string, error) {
	rel, err := validateAgentPath(path)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrOutsideProject, err)
	}
	if rel == "." || rel == "" {
		return "", "", fmt.Errorf("path must name a file")
	}
	first := strings.Split(rel, string(filepath.Separator))[0]
	if protectedDirs[strings.ToLower(first)] {
		return "", "", fmt.Errorf("%w: %s", ErrProtectedPath, rel)
	}
	if isSecretConfigPath(rel) {
		return "", "", fmt.Errorf("%w: %s may contain credentials", ErrProtectedPath, rel)
	}

	full := filepath.Join(g.root, rel)
	if !withinRoot(g.root, full) {
		return "", "", fmt.Errorf("%w: %s", ErrOutsideProject, rel)
	}
	if err := g.rejectSymlinkComponents(rel); err != nil {
		return "", "", err
	}
	return rel, full, nil
}

// rejectSymlinkComponents refuses a path that crosses a symlink. A dangling
// symlink resolves inside the root, so canonical-path checking alone is not
// enough; writes never follow links.
func (g *EditGuard) rejectSymlinkComponents(rel string) error {
	cur := g.root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspect %s: %w", rel, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s crosses a symlink", ErrOutsideProject, rel)
		}
	}
	return nil
}

// CheckContent rejects binary or oversized content before it reaches disk.
func (g *EditGuard) CheckContent(content []byte) error {
	if len(content) > g.maxSize {
		return fmt.Errorf("%w: %d bytes (max %d)", ErrFileTooLarge, len(content), g.maxSize)
	}
	if bytes.IndexByte(content, 0) >= 0 {
		return fmt.Errorf("%w: NUL byte", ErrBinaryFile)
	}
	return nil
}

// ReadCurrent returns the current bytes and mode. existed is false for a new
// file; a size violation is an error rather than a partial read.
func (g *EditGuard) ReadCurrent(rel, full string) (content []byte, mode fs.FileMode, existed bool, err error) {
	info, statErr := os.Lstat(full)
	if errors.Is(statErr, fs.ErrNotExist) {
		return nil, 0, false, nil
	}
	if statErr != nil {
		return nil, 0, false, fmt.Errorf("read %s: %w", rel, statErr)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, 0, false, fmt.Errorf("%w: %s is a symlink", ErrOutsideProject, rel)
	}
	if info.IsDir() {
		return nil, 0, false, fmt.Errorf("%s is a directory", rel)
	}
	if info.Size() > int64(g.maxSize) {
		return nil, 0, false, fmt.Errorf("%w: %d bytes (max %d)", ErrFileTooLarge, info.Size(), g.maxSize)
	}
	data, readErr := os.ReadFile(full)
	if readErr != nil {
		return nil, 0, false, fmt.Errorf("read %s: %w", rel, readErr)
	}
	return data, info.Mode().Perm(), true, nil
}

// withinRoot reports whether path stays inside root after resolving symlinks.
func withinRoot(root, path string) bool {
	rel, err := filepath.Rel(canonicalPath(root), canonicalPath(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// HashContent returns the stable SHA-256 used for stale-write detection.
func HashContent(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// EditRequest is one file write proposed by the agent.
type EditRequest struct {
	// Path is relative to the worktree root.
	Path string
	// Content is the complete new file body.
	Content []byte
	// ExpectedHash must match the current file for an existing file.
	ExpectedHash string
	// Create requires the file not to exist.
	Create bool
}

// EditResult describes an applied write.
type EditResult struct {
	Path       string
	SnapshotID string
	Hash       string
	Bytes      int
	Created    bool
}

// EditApplier applies guarded writes and records a snapshot before each one.
type EditApplier struct {
	guard     *EditGuard
	snapshots *SnapshotStore
}

// NewEditApplier creates an applier for the given guard and snapshot store.
func NewEditApplier(guard *EditGuard, snapshots *SnapshotStore) (*EditApplier, error) {
	if guard == nil {
		return nil, fmt.Errorf("edit guard is nil")
	}
	if snapshots == nil {
		return nil, fmt.Errorf("snapshot store is nil")
	}
	return &EditApplier{guard: guard, snapshots: snapshots}, nil
}

// Apply validates, snapshots and atomically writes one file.
func (a *EditApplier) Apply(req EditRequest) (EditResult, error) {
	if err := a.guard.RequireWrite(); err != nil {
		return EditResult{}, err
	}
	if err := a.guard.CheckContent(req.Content); err != nil {
		return EditResult{}, err
	}
	rel, full, err := a.guard.Resolve(req.Path)
	if err != nil {
		return EditResult{}, err
	}

	current, mode, existed, err := a.guard.ReadCurrent(rel, full)
	if err != nil {
		return EditResult{}, err
	}
	if err := checkRequestState(req, rel, current, existed); err != nil {
		return EditResult{}, err
	}

	snapshot, err := a.snapshots.Create([]SnapshotInput{{
		Path:    rel,
		Content: current,
		Mode:    mode,
		Existed: existed,
	}})
	if err != nil {
		return EditResult{}, fmt.Errorf("snapshot %s: %w", rel, err)
	}
	if existed {
		latest, _, _, readErr := a.guard.ReadCurrent(rel, full)
		if readErr != nil {
			return EditResult{}, readErr
		}
		if HashContent(latest) != req.ExpectedHash {
			return EditResult{}, fmt.Errorf("%w: %s", ErrStaleContent, rel)
		}
	}

	if err := writeFileAtomic(full, req.Content, mode, existed); err != nil {
		return EditResult{}, fmt.Errorf("write %s: %w", rel, err)
	}
	return EditResult{
		Path:       rel,
		SnapshotID: snapshot.ID,
		Hash:       HashContent(req.Content),
		Bytes:      len(req.Content),
		Created:    !existed,
	}, nil
}

// checkRequestState enforces create/update rules and the expected hash.
func checkRequestState(req EditRequest, rel string, current []byte, existed bool) error {
	if req.Create {
		if existed {
			return fmt.Errorf("%s already exists; retry with expected_hash=%q, or use a patch",
				rel, HashContent(current))
		}
		if req.ExpectedHash != "" {
			return fmt.Errorf("expected_hash is only valid for an existing file")
		}
		return nil
	}
	if !existed {
		return fmt.Errorf("%s does not exist; retry with create=true", rel)
	}
	if req.ExpectedHash == "" {
		return fmt.Errorf("expected_hash is required for %s; use expected_hash=%q", rel, HashContent(current))
	}
	if HashContent(current) != req.ExpectedHash {
		return fmt.Errorf("%w: %s; current hash is %q", ErrStaleContent, rel, HashContent(current))
	}
	return nil
}

// writeFileAtomic writes content through a temporary file in the same
// directory, preserving mode and replacing the destination on success.
//
//nolint:gocognit // write, chmod, close and rollback are one linear sequence.
func writeFileAtomic(full string, content []byte, mode fs.FileMode, existed bool) (err error) {
	parent := filepath.Dir(full)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	if !existed {
		mode = 0o644
	}
	tmp, err := os.CreateTemp(parent, ".teammate-write-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	closed := false
	defer func() {
		if err == nil {
			return
		}
		if !closed {
			if closeErr := tmp.Close(); closeErr != nil && !errors.Is(closeErr, os.ErrClosed) {
				err = errors.Join(err, closeErr)
			}
		}
		if removeErr := os.Remove(tmpName); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	if _, err = tmp.Write(content); err != nil {
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	closed = true
	return os.Rename(tmpName, full)
}

// SnapshotInput describes one file to record before a write.
type SnapshotInput struct {
	Path    string
	Content []byte
	Mode    fs.FileMode
	Existed bool
}

// SnapshotManifest is the on-disk record of one edit.
type SnapshotManifest struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
	// Root is the worktree the snapshot was taken in. Restore refuses a
	// snapshot from another checkout, where the same relative paths name
	// different user files.
	Root  string           `json:"root"`
	Files []SnapshotRecord `json:"files"`
}

// SnapshotRecord describes one file in a manifest.
type SnapshotRecord struct {
	Path    string `json:"path"`
	Existed bool   `json:"existed"`
	Mode    uint32 `json:"mode,omitempty"`
	Hash    string `json:"hash,omitempty"`
}

// SnapshotStore writes pre-edit bytes under .teammate/edits and restores them.
type SnapshotStore struct {
	root string
	now  func() time.Time
	seq  atomic.Uint64
	mu   sync.Mutex
}

// NewSnapshotStore creates a store rooted at root.
func NewSnapshotStore(root string) (*SnapshotStore, error) {
	if root == "" {
		return nil, fmt.Errorf("snapshot root is empty")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("snapshot root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("snapshot root is not a directory")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve snapshot root: %w", err)
	}
	return &SnapshotStore{root: abs, now: time.Now}, nil
}

// Create records the supplied files and returns the manifest.
func (s *SnapshotStore) Create(files []SnapshotInput) (*SnapshotManifest, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("snapshot needs at least one file")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	id := fmt.Sprintf("%s-%06d", s.now().UTC().Format("20060102T150405.000000000"), s.seq.Add(1))
	dir := filepath.Join(s.root, ".teammate", "edits", id)
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o700); err != nil {
		return nil, err
	}

	manifest := &SnapshotManifest{ID: id, CreatedAt: s.now().UTC().Format(time.RFC3339Nano), Root: s.root}
	for _, file := range files {
		if err := s.writeRecord(dir, manifest, file); err != nil {
			if removeErr := os.RemoveAll(dir); removeErr != nil {
				return nil, fmt.Errorf("%w (cleanup: %v)", err, removeErr)
			}
			return nil, err
		}
	}
	if err := writeJSONAtomic(filepath.Join(dir, "manifest.json"), manifest); err != nil {
		if removeErr := os.RemoveAll(dir); removeErr != nil {
			return nil, fmt.Errorf("%w (cleanup: %v)", err, removeErr)
		}
		return nil, err
	}
	return manifest, nil
}

// writeRecord copies one file into the snapshot directory.
func (s *SnapshotStore) writeRecord(dir string, manifest *SnapshotManifest, file SnapshotInput) error {
	rel, err := validateAgentPath(file.Path)
	if err != nil {
		return err
	}
	record := SnapshotRecord{Path: rel, Existed: file.Existed}
	if file.Existed {
		record.Mode = uint32(file.Mode.Perm())
		record.Hash = HashContent(file.Content)
		target := filepath.Join(dir, "files", rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(target, file.Content, 0o600); err != nil {
			return err
		}
	}
	manifest.Files = append(manifest.Files, record)
	return nil
}

// validateSnapshotID rejects traversal in an identifier.
func validateSnapshotID(id string) error {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\`) {
		return fmt.Errorf("invalid snapshot id %q", id)
	}
	return nil
}

// Restore returns the files in id to their recorded state.
func (s *SnapshotStore) Restore(id string) error {
	if err := validateSnapshotID(id); err != nil {
		return err
	}
	dir := filepath.Join(s.root, ".teammate", "edits", id)
	manifest, err := readManifest(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return err
	}
	if manifest.Root != s.root {
		return fmt.Errorf("%w: snapshot root %q, restore root %q", ErrSnapshotRoot, manifest.Root, s.root)
	}
	for _, record := range manifest.Files {
		if err := s.restoreRecord(dir, record); err != nil {
			return err
		}
	}
	return nil
}

// restoreRecord restores one file or removes one that did not exist.
func (s *SnapshotStore) restoreRecord(dir string, record SnapshotRecord) error {
	rel, err := validateAgentPath(record.Path)
	if err != nil {
		return err
	}
	full := filepath.Join(s.root, rel)
	if !withinRoot(s.root, full) {
		return fmt.Errorf("%w: %s", ErrOutsideProject, rel)
	}
	if !record.Existed {
		if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", rel, err)
		}
		return nil
	}
	data, err := readLimited(filepath.Join(dir, "files", rel), maxEditFileSize)
	if err != nil {
		return fmt.Errorf("read snapshot %s: %w", rel, err)
	}
	return writeFileAtomic(full, data, fs.FileMode(record.Mode), true)
}

// readLimited reads path and refuses files larger than limit bytes. The rule
// is applied before the read so a corrupted or hostile file cannot exhaust
// memory.
func readLimited(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("%w: %d bytes", ErrFileTooLarge, info.Size())
	}
	return os.ReadFile(path)
}

// List returns the stored manifests, newest first.
func (s *SnapshotStore) List() ([]SnapshotManifest, error) {
	dir := filepath.Join(s.root, ".teammate", "edits")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	manifests := make([]SnapshotManifest, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifest, readErr := readManifest(filepath.Join(dir, entry.Name(), "manifest.json"))
		if readErr != nil {
			return nil, readErr
		}
		manifests = append(manifests, *manifest)
	}
	sort.Slice(manifests, func(i, j int) bool {
		return manifests[i].ID > manifests[j].ID
	})
	return manifests, nil
}

// readManifest loads and validates one manifest.
func readManifest(path string) (*SnapshotManifest, error) {
	data, err := readLimited(path, maxEditFileSize)
	if err != nil {
		return nil, fmt.Errorf("read snapshot manifest: %w", err)
	}
	var manifest SnapshotManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parse snapshot manifest: %w", err)
	}
	if err := validateSnapshotID(manifest.ID); err != nil {
		return nil, err
	}
	return &manifest, nil
}

// writeJSONAtomic writes a JSON document through a temporary file.
func writeJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data, 0o600, true)
}

// patchHunk is one @@ block in a unified diff.
type patchHunk struct {
	oldStart int
	oldCount int
	newStart int
	newCount int
	lines    []string
}

// hunkHeader matches "@@ -a,b +c,d @@".
var hunkHeader = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@`)

// PatchRequest is one unified-diff edit for an existing file.
type PatchRequest struct {
	Path         string
	Patch        string
	ExpectedHash string
}

// ApplyPatch applies a single-file unified diff after guard and hash checks.
func (a *EditApplier) ApplyPatch(req PatchRequest) (EditResult, error) {
	_, full, err := a.guard.Resolve(req.Path)
	if err != nil {
		return EditResult{}, err
	}
	current, _, existed, err := a.guard.ReadCurrent(req.Path, full)
	if err != nil {
		return EditResult{}, err
	}
	if !existed {
		return EditResult{}, fmt.Errorf("%s does not exist; use write_file", req.Path)
	}
	if req.ExpectedHash == "" {
		return EditResult{}, fmt.Errorf("expected_hash is required for %s; use expected_hash=%q", req.Path, HashContent(current))
	}
	if HashContent(current) != req.ExpectedHash {
		return EditResult{}, fmt.Errorf("%w: %s; current hash is %q", ErrStaleContent, req.Path, HashContent(current))
	}
	patched, err := applyUnifiedDiff(current, req.Patch)
	if err != nil {
		return EditResult{}, err
	}
	return a.Apply(EditRequest{
		Path:         req.Path,
		Content:      patched,
		ExpectedHash: req.ExpectedHash,
	})
}

// ApplyUnifiedDiff applies one file's unified diff to old content and returns
// the patched bytes. It is the same applier the feature pipeline uses, exported
// so the MCP apply_patch tool cannot drift from it. The caller owns the read,
// the hash check and the write.
func ApplyUnifiedDiff(old []byte, patch string) ([]byte, error) {
	return applyUnifiedDiff(old, patch)
}

// applyUnifiedDiff applies one file's hunks to old bytes.
func applyUnifiedDiff(old []byte, patch string) ([]byte, error) {
	hunks, err := parseHunks(patch)
	if err != nil {
		return nil, err
	}
	trailing := len(old) > 0 && old[len(old)-1] == '\n'
	oldLines := splitLines(old)
	out := make([]string, 0, len(oldLines)+len(hunks))
	cursor := 0

	for _, hunk := range hunks {
		target := hunk.oldStart - 1
		if hunk.oldCount == 0 {
			target = hunk.oldStart
		}
		if target < cursor || target > len(oldLines) {
			return nil, fmt.Errorf("patch hunk is out of order at line %d", hunk.oldStart)
		}
		out = append(out, oldLines[cursor:target]...)
		var err error
		out, cursor, err = applyHunk(out, oldLines, target, hunk)
		if err != nil {
			return nil, err
		}
	}
	out = append(out, oldLines[cursor:]...)

	result := strings.Join(out, "\n")
	if trailing && len(out) > 0 {
		result += "\n"
	}
	return []byte(result), nil
}

// splitLines splits old bytes without inventing a final empty line.
func splitLines(old []byte) []string {
	if len(old) == 0 {
		return nil
	}
	text := strings.TrimSuffix(string(old), "\n")
	return strings.Split(text, "\n")
}

// applyHunk verifies and applies one hunk, returning the new output and
// old-line cursor.
func applyHunk(out, oldLines []string, target int, hunk patchHunk) ([]string, int, error) {
	for _, line := range hunk.lines {
		if line == "" {
			continue
		}
		prefix, body := line[0], line[1:]
		switch prefix {
		case ' ':
			if target >= len(oldLines) || oldLines[target] != body {
				return nil, 0, fmt.Errorf("patch context does not match at line %d", target+1)
			}
			out = append(out, body)
			target++
		case '-':
			if target >= len(oldLines) || oldLines[target] != body {
				return nil, 0, fmt.Errorf("patch removal does not match at line %d", target+1)
			}
			target++
		case '+':
			out = append(out, body)
		default:
			return nil, 0, fmt.Errorf("unsupported patch line %q", line)
		}
	}
	return out, target, nil
}

// parseHunks reads and validates the hunk headers and line counts.
//
//nolint:gocognit,gocyclo // a flat parser over header and body line kinds.
func parseHunks(patch string) ([]patchHunk, error) {
	var hunks []patchHunk
	var current *patchHunk
	seenHunk := false
	for _, raw := range strings.Split(patch, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if strings.HasPrefix(line, "\\ No newline") {
			continue
		}
		if strings.HasPrefix(line, "@@ ") {
			hunk, err := parseHunkHeader(line)
			if err != nil {
				return nil, err
			}
			hunks = append(hunks, hunk)
			current = &hunks[len(hunks)-1]
			seenHunk = true
			continue
		}
		if current == nil || line == "" {
			continue
		}
		if !seenHunk && (strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+++")) {
			continue
		}
		if line[0] != ' ' && line[0] != '-' && line[0] != '+' {
			return nil, fmt.Errorf("unsupported patch line %q", line)
		}
		current.lines = append(current.lines, line)
	}
	if len(hunks) == 0 {
		return nil, fmt.Errorf("patch has no hunks")
	}
	for _, hunk := range hunks {
		if err := validateHunkCounts(hunk); err != nil {
			return nil, err
		}
	}
	return hunks, nil
}

// parseHunkHeader parses one @@ header.
func parseHunkHeader(line string) (patchHunk, error) {
	match := hunkHeader.FindStringSubmatch(line)
	if match == nil {
		return patchHunk{}, fmt.Errorf("invalid hunk header %q", line)
	}
	oldCount, err := parseCount(match[2], 1)
	if err != nil {
		return patchHunk{}, err
	}
	newCount, err := parseCount(match[4], 1)
	if err != nil {
		return patchHunk{}, err
	}
	oldStart, err := strconv.Atoi(match[1])
	if err != nil {
		return patchHunk{}, fmt.Errorf("invalid hunk start: %w", err)
	}
	newStart, err := strconv.Atoi(match[3])
	if err != nil {
		return patchHunk{}, fmt.Errorf("invalid hunk start: %w", err)
	}
	return patchHunk{oldStart: oldStart, oldCount: oldCount, newStart: newStart, newCount: newCount}, nil
}

// parseCount parses an optional hunk line count.
func parseCount(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid hunk count: %w", err)
	}
	return n, nil
}

// validateHunkCounts verifies the header matches the body.
func validateHunkCounts(hunk patchHunk) error {
	oldCount, newCount := 0, 0
	for _, line := range hunk.lines {
		switch line[0] {
		case ' ':
			oldCount++
			newCount++
		case '-':
			oldCount++
		case '+':
			newCount++
		}
	}
	if oldCount != hunk.oldCount || newCount != hunk.newCount {
		return fmt.Errorf("hunk counts do not match: header %d/%d, body %d/%d",
			hunk.oldCount, hunk.newCount, oldCount, newCount)
	}
	return nil
}
