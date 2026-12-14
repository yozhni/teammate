package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/yozhni/teammate/internal/agent"
)

// registerWriteTools adds the mutating tools. It is called only when the
// policy is enabled, so a read-only server never advertises them.
func registerWriteTools(s *server.MCPServer, policy WritePolicy) {
	s.AddTool(writeFileTool(), handleWriteFile(policy))
	s.AddTool(applyPatchTool(), handleApplyPatch(policy))
	s.AddTool(runTestsTool(), handleRunTests(policy))
}

func writeFileTool() mcp.Tool {
	return mcp.NewTool("write_file",
		mcp.WithDescription("Write a complete file inside the project root. Creates the file or replaces its content; the parent directory must exist."),
		mcp.WithString("path", mcp.Description("Relative path from the project root, e.g. 'internal/mcp/tools.go'. No absolute paths or '..'"), mcp.Required()),
		mcp.WithString("content", mcp.Description("Complete new file content"), mcp.Required()),
	)
}

func applyPatchTool() mcp.Tool {
	return mcp.NewTool("apply_patch",
		mcp.WithDescription("Apply one unified diff to an existing file inside the project root. The patch is only written when expected_hash matches the current content."),
		mcp.WithString("path", mcp.Description("Relative path from the project root"), mcp.Required()),
		mcp.WithString("patch", mcp.Description("Unified diff hunks for this single file"), mcp.Required()),
		mcp.WithString("expected_hash", mcp.Description("SHA-256 of the current file content; the patch is refused when it does not match"), mcp.Required()),
	)
}

func runTestsTool() mcp.Tool {
	return mcp.NewTool("run_tests",
		mcp.WithDescription("Run the project's configured test command (agent.test_command) inside the sandbox and return its exit code and output."),
	)
}

func handleWriteFile(policy WritePolicy) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !policy.Enabled {
			return mcp.NewToolResultError("write tools are disabled; set agent.edits: allow"), nil
		}
		full, err := resolveWritePath(policy.Root, req.GetString("path", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		content := req.GetString("content", "")
		if policy.MaxFileSize > 0 && len(content) > policy.MaxFileSize {
			return mcp.NewToolResultError(fmt.Sprintf("content too large (%d bytes, max %d)", len(content), policy.MaxFileSize)), nil
		}
		if info, statErr := os.Lstat(full); statErr == nil && info.IsDir() {
			return mcp.NewToolResultError("path is a directory, not a file"), nil
		}
		if err := atomicWrite(full, []byte(content)); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("wrote %d bytes to %s", len(content), relToRoot(policy.Root, full))), nil
	}
}

func handleApplyPatch(policy WritePolicy) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !policy.Enabled {
			return mcp.NewToolResultError("write tools are disabled; set agent.edits: allow"), nil
		}
		text, err := applyPatchToRoot(policy, req.GetString("path", ""), req.GetString("patch", ""), req.GetString("expected_hash", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(text), nil
	}
}

// applyPatchToRoot validates, hash-checks, patches and writes one file. Every
// step either returns a message for the client or leaves the file unchanged.
func applyPatchToRoot(policy WritePolicy, rel, patch, expected string) (string, error) {
	full, err := resolveWritePath(policy.Root, rel)
	if err != nil {
		return "", err
	}
	if expected == "" {
		return "", fmt.Errorf("expected_hash is required")
	}
	current, err := readCappedFile(policy, full, rel)
	if err != nil {
		return "", err
	}
	if actual := agent.HashContent(current); actual != expected {
		return "", fmt.Errorf("stale content: current hash is %q", actual)
	}
	patched, err := agent.ApplyUnifiedDiff(current, patch)
	if err != nil {
		return "", err
	}
	if policy.MaxFileSize > 0 && len(patched) > policy.MaxFileSize {
		return "", fmt.Errorf("patched file too large (%d bytes, max %d)", len(patched), policy.MaxFileSize)
	}
	if err := atomicWrite(full, patched); err != nil {
		return "", err
	}
	return fmt.Sprintf("patched %s (%d bytes)", relToRoot(policy.Root, full), len(patched)), nil
}

// readCappedFile reads full after checking the configured size cap, so a
// client cannot ask apply_patch to load an oversized file into memory.
func readCappedFile(policy WritePolicy, full, rel string) ([]byte, error) {
	if policy.MaxFileSize > 0 {
		info, err := os.Stat(full)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		if info.Size() > int64(policy.MaxFileSize) {
			return nil, fmt.Errorf("file too large (%d bytes, max %d)", info.Size(), policy.MaxFileSize)
		}
	}
	content, err := os.ReadFile(full) //nolint:gosec // path is confined to the configured root by resolveWritePath.
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", rel, err)
	}
	return content, nil
}

func handleRunTests(policy WritePolicy) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !policy.Enabled {
			return mcp.NewToolResultError("write tools are disabled; set agent.edits: allow"), nil
		}
		if strings.TrimSpace(policy.TestCommand) == "" {
			return mcp.NewToolResultError("run_tests is not configured; set agent.test_command"), nil
		}
		runner, err := agent.NewTestRunner(agent.TestRunnerConfig{
			Root:               policy.Root,
			Command:            policy.TestCommand,
			Timeout:            policy.TestTimeout,
			Sandbox:            policy.Sandbox,
			SandboxImage:       policy.SandboxImage,
			SandboxModuleCache: policy.SandboxModuleCache,
		})
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := runner.Run(ctx)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		payload, marshalErr := json.Marshal(result)
		if marshalErr != nil {
			return mcp.NewToolResultError(fmt.Sprintf("encode result: %v", marshalErr)), nil
		}
		return mcp.NewToolResultText(string(payload)), nil
	}
}

// resolveWritePath turns a client path into an absolute path confined to root.
// It rejects absolute paths, `..`, a symlinked file, and a parent directory
// that resolves outside the root (a symlinked directory would otherwise let a
// write escape).
func resolveWritePath(root, rel string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", fmt.Errorf("write root is not configured")
	}
	cleaned, err := validatePath(rel)
	if err != nil {
		return "", err
	}
	full := filepath.Join(root, cleaned)
	inside, err := filepath.Rel(root, full)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes the project root")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve project root: %w", err)
	}
	realParent, err := filepath.EvalSymlinks(filepath.Dir(full))
	if err != nil {
		return "", fmt.Errorf("parent directory does not exist: %w", err)
	}
	if realParent != realRoot {
		parentRel, relErr := filepath.Rel(realRoot, realParent)
		if relErr != nil || parentRel == ".." || strings.HasPrefix(parentRel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("parent directory escapes the project root")
		}
	}
	if info, statErr := os.Lstat(full); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("symlinks not allowed")
	}
	return full, nil
}

// atomicWrite writes to a temporary file in the same directory and renames it
// over the target, so a failure leaves the previous content in place.
func atomicWrite(full string, content []byte) (err error) {
	dir := filepath.Dir(full)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(full)+".tmp-")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err = tmp.Write(content); err != nil {
		cerr := tmp.Close()
		return fmt.Errorf("write temporary file: %w", errors.Join(err, cerr))
	}
	if err = tmp.Chmod(0o644); err != nil {
		cerr := tmp.Close()
		return fmt.Errorf("chmod temporary file: %w", errors.Join(err, cerr))
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close temporary file: %w", err)
	}
	if err = os.Rename(tmpName, full); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(full), err)
	}
	return nil
}

// relToRoot renders a path relative to root for user-facing results; it never
// leaks the absolute root.
func relToRoot(root, full string) string {
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return filepath.Base(full)
	}
	return rel
}
