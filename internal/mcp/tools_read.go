package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/yozhni/teammate/internal/parser"
)

const maxFileSize = 50 * 1024 * 1024 // 50MB

func validatePath(path string) (string, error) {
	if filepath.IsAbs(path) {
		return "", fmt.Errorf("absolute paths not allowed")
	}
	cleaned := filepath.Clean(path)
	if strings.Contains(cleaned, "..") {
		return "", fmt.Errorf("path contains '..'")
	}
	return cleaned, nil
}

// rejectSymlink checks if path is a symlink using os.Lstat.
// Note: There is a TOCTOU race between this check and subsequent file operations.
// Mitigating this fully would require O_NOFOLLOW (Linux-only) and platform-specific
// build tags. For this project, the risk is accepted as negligible since exploiting
// it requires write access to the target path.
func rejectSymlink(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlinks not allowed")
	}
	return nil
}

func readFileTool() mcp.Tool {
	return mcp.NewTool("read_file",
		mcp.WithDescription("Read file content with optional line range"),
		mcp.WithString("path", mcp.Description("Relative path from project root, e.g. 'internal/mcp/tools.go'. No absolute paths or ~"), mcp.Required()),
		mcp.WithNumber("start_line", mcp.Description("Start line (1-indexed, optional)")),
		mcp.WithNumber("end_line", mcp.Description("End line (1-indexed, optional)")),
	)
}

func handleReadFile(_ *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		rawPath := req.GetString("path", "")
		startLine := req.GetInt("start_line", 0)
		endLine := req.GetInt("end_line", 0)

		path, err := validatePath(rawPath)
		if err != nil {
			return mcp.NewToolResultError("invalid path"), nil
		}

		if err := rejectSymlink(path); err != nil {
			return mcp.NewToolResultError("symlinks not allowed"), nil
		}

		info, err := os.Stat(path)
		if err != nil {
			return mcp.NewToolResultError("file not found"), nil
		}
		if info.IsDir() {
			return mcp.NewToolResultError("path is a directory, not a file"), nil
		}
		if info.Size() > maxFileSize {
			return mcp.NewToolResultError("file too large (max 50MB)"), nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return mcp.NewToolResultError("failed to read file"), nil
		}

		lines := strings.Split(string(data), "\n")

		if startLine > 0 || endLine > 0 {
			if startLine < 1 {
				startLine = 1
			}
			if endLine > len(lines) || endLine == 0 {
				endLine = len(lines)
			}
			if startLine > len(lines) {
				return mcp.NewToolResultError(fmt.Sprintf("start_line %d exceeds file length %d", startLine, len(lines))), nil
			}
			if startLine > endLine {
				return mcp.NewToolResultError("start_line must be <= end_line"), nil
			}
			lines = lines[startLine-1 : endLine]
		}

		var sb strings.Builder
		offset := 0
		if startLine > 0 {
			offset = startLine - 1
		}
		for i, line := range lines {
			fmt.Fprintf(&sb, "%d: %s\n", i+1+offset, line)
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func listFilesTool() mcp.Tool {
	return mcp.NewTool("list_files",
		mcp.WithDescription("List project files, optionally filtered by extension"),
		mcp.WithString("path", mcp.Description("Directory path (default: current directory)")),
		mcp.WithString("extension", mcp.Description("File extension filter (e.g., '.go', '.py')")),
	)
}

var skipDirs = map[string]bool{
	".git":         true,
	"vendor":       true,
	"node_modules": true,
}

func handleListFiles(_ *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		dir := req.GetString("path", ".")
		ext := req.GetString("extension", "")

		cleanDir, err := validatePath(dir)
		if err != nil {
			return mcp.NewToolResultError("invalid path"), nil
		}

		if err := rejectSymlink(cleanDir); err != nil {
			return mcp.NewToolResultError("symlinks not allowed"), nil
		}

		info, err := os.Stat(cleanDir)
		if err != nil {
			return mcp.NewToolResultError("directory not found"), nil
		}
		if !info.IsDir() {
			return mcp.NewToolResultError("path is a file, not a directory"), nil
		}

		var files []string

		err = filepath.Walk(cleanDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			if info.IsDir() {
				if skipDirs[info.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if ext != "" && !strings.HasSuffix(path, ext) {
				return nil
			}
			files = append(files, path)
			return nil
		})
		if err != nil {
			return mcp.NewToolResultError("failed to walk directory"), nil
		}

		var sb strings.Builder
		for _, f := range files {
			fmt.Fprintf(&sb, "%s\n", f)
		}

		if len(files) == 0 {
			sb.WriteString("No files found.")
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func getStructureTool() mcp.Tool {
	return mcp.NewTool("get_structure",
		mcp.WithDescription("Get AST structure of a file (functions, types, imports)"),
		mcp.WithString("path", mcp.Description("File path relative to project root"), mcp.Required()),
	)
}

func handleGetStructure(_ *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		rawPath := req.GetString("path", "")

		path, err := validatePath(rawPath)
		if err != nil {
			return mcp.NewToolResultError("invalid path"), nil
		}

		if err := rejectSymlink(path); err != nil {
			return mcp.NewToolResultError("symlinks not allowed"), nil
		}

		info, err := os.Stat(path)
		if err != nil {
			return mcp.NewToolResultError("path not found"), nil
		}
		if info.IsDir() {
			return mcp.NewToolResultError("path is a directory, not a file"), nil
		}

		p := parser.CreateParser()

		tree, src, lang, err := p.ParseFileAuto(path)
		if err != nil {
			return mcp.NewToolResultError("failed to parse file"), nil
		}

		var chunks []parser.Chunk
		if tree != nil && lang != nil {
			chunks = parser.ExtractChunks(tree, src, lang)
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "File: %s\n", path)

		byType := make(map[string][]parser.Chunk)
		for _, c := range chunks {
			byType[string(c.Type)] = append(byType[string(c.Type)], c)
		}

		for chunkType, chunkList := range byType {
			fmt.Fprintf(&sb, "\n%s (%d):\n", chunkType, len(chunkList))
			for _, c := range chunkList {
				fmt.Fprintf(&sb, "  - %s (line %d-%d)\n", c.Name, c.StartRow, c.EndRow)
			}
		}

		if len(chunks) == 0 {
			sb.WriteString("\nNo structure found.")
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: sb.String()}},
		}, nil
	}
}
