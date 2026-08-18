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

// validateAndStatFile validates the path, checks for symlinks, and verifies file size.
func validateAndStatFile(path string, maxFileSize int) (string, os.FileInfo, error) {
	cleaned, err := validatePath(path)
	if err != nil {
		return "", nil, err
	}
	if err := rejectSymlink(cleaned); err != nil {
		return "", nil, err
	}
	info, err := os.Stat(cleaned)
	if err != nil {
		return "", nil, err
	}
	if info.IsDir() {
		return "", nil, fmt.Errorf("path is a directory, not a file")
	}
	if maxFileSize > 0 && info.Size() > int64(maxFileSize) {
		return "", nil, fmt.Errorf("file too large (max %d bytes)", maxFileSize)
	}
	return cleaned, info, nil
}

func sliceLines(lines []string, startLine, endLine int) ([]string, int, error) {
	if startLine > 0 || endLine > 0 {
		if startLine < 1 {
			startLine = 1
		}
		if endLine > len(lines) || endLine == 0 {
			endLine = len(lines)
		}
		if startLine > len(lines) {
			return nil, 0, fmt.Errorf("start_line %d exceeds file length %d", startLine, len(lines))
		}
		if startLine > endLine {
			return nil, 0, fmt.Errorf("start_line must be <= end_line")
		}
		return lines[startLine-1 : endLine], startLine - 1, nil
	}
	return lines, 0, nil
}

func formatNumberedLines(lines []string, offset int) string {
	var sb strings.Builder
	for i, line := range lines {
		fmt.Fprintf(&sb, "%d: %s\n", i+1+offset, line)
	}
	return sb.String()
}

func handleReadFile(_ *ReadyIndexer, maxFileSize int) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		rawPath := req.GetString("path", "")
		startLine := req.GetInt("start_line", 0)
		endLine := req.GetInt("end_line", 0)

		path, _, err := validateAndStatFile(rawPath, maxFileSize)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return mcp.NewToolResultError("failed to read file"), nil
		}

		lines := strings.Split(string(data), "\n")

		lines, offset, err := sliceLines(lines, startLine, endLine)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: formatNumberedLines(lines, offset)}},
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

func validateAndStatDir(path string) (string, error) {
	cleaned, err := validatePath(path)
	if err != nil {
		return "", err
	}
	if err := rejectSymlink(cleaned); err != nil {
		return "", err
	}
	info, err := os.Stat(cleaned)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("path is a file, not a directory")
	}
	return cleaned, nil
}

func collectFiles(dir string, ext string) ([]string, error) {
	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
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
	return files, err
}

func formatFileList(files []string) string {
	var sb strings.Builder
	for _, f := range files {
		fmt.Fprintf(&sb, "%s\n", f)
	}
	if len(files) == 0 {
		sb.WriteString("No files found.")
	}
	return sb.String()
}

func handleListFiles(_ *ReadyIndexer) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		dir := req.GetString("path", ".")
		ext := req.GetString("extension", "")

		cleanDir, err := validateAndStatDir(dir)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		files, err := collectFiles(cleanDir, ext)
		if err != nil {
			return mcp.NewToolResultError("failed to walk directory"), nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: formatFileList(files)}},
		}, nil
	}
}

func getStructureTool() mcp.Tool {
	return mcp.NewTool("get_structure",
		mcp.WithDescription("Get AST structure of a file (functions, types, imports)"),
		mcp.WithString("path", mcp.Description("File path relative to project root"), mcp.Required()),
	)
}

func validateAndStatForRead(path string) (string, error) {
	cleaned, err := validatePath(path)
	if err != nil {
		return "", err
	}
	if err := rejectSymlink(cleaned); err != nil {
		return "", err
	}
	info, err := os.Stat(cleaned)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("path is a directory, not a file")
	}
	return cleaned, nil
}

func parseFileChunks(p parser.Parser, path string) ([]parser.Chunk, error) {
	tree, src, lang, err := p.ParseFileAuto(path)
	if err != nil {
		return nil, err
	}
	if tree != nil && lang != nil {
		return parser.ExtractChunks(tree, src, lang), nil
	}
	return nil, nil
}

func groupChunksByType(chunks []parser.Chunk) map[string][]parser.Chunk {
	byType := make(map[string][]parser.Chunk)
	for _, c := range chunks {
		byType[string(c.Type)] = append(byType[string(c.Type)], c)
	}
	return byType
}

func formatStructure(path string, chunks []parser.Chunk) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "File: %s\n", path)

	if len(chunks) == 0 {
		sb.WriteString("\nNo structure found.")
		return sb.String()
	}

	byType := groupChunksByType(chunks)
	for chunkType, chunkList := range byType {
		fmt.Fprintf(&sb, "\n%s (%d):\n", chunkType, len(chunkList))
		for _, c := range chunkList {
			fmt.Fprintf(&sb, "  - %s (line %d-%d)\n", c.Name, c.StartRow, c.EndRow)
		}
	}

	return sb.String()
}

func handleGetStructure(_ *ReadyIndexer, p parser.Parser) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		rawPath := req.GetString("path", "")

		path, err := validateAndStatForRead(rawPath)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		chunks, err := parseFileChunks(p, path)
		if err != nil {
			return mcp.NewToolResultError("failed to parse file"), nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{mcp.TextContent{Type: "text", Text: formatStructure(path, chunks)}},
		}, nil
	}
}
