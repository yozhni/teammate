package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/yozhni/teammate/internal/parser"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: spike <source-file>\n")
		os.Exit(1)
	}

	path := os.Args[1]
	cleanPath, err := parser.ValidatePath(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: invalid file path\n")
		os.Exit(1)
	}

	p := parser.CreateParser()

	tree, src, lang, err := p.ParseFileAuto(cleanPath)
	if err != nil {
		msg := err.Error()
		msg = strings.ReplaceAll(msg, cleanPath, "<path>")
		fmt.Fprintf(os.Stderr, "error: %s\n", msg)
		os.Exit(1)
	}

	chunks := parser.ExtractChunks(tree, src, lang)

	fmt.Printf("Detected language: %s\n", lang.Name)
	fmt.Printf("Extracted %d chunks:\n\n", len(chunks))

	for i, chunk := range chunks {
		lines := strings.Split(string(src[chunk.StartByte:chunk.EndByte]), "\n")
		preview := strings.Join(lines, "\n")
		fmt.Printf("--- Chunk %d: [%s] %s (lines %d-%d) ---\n%s\n\n",
			i+1, chunk.Type, chunk.Name, chunk.StartRow+1, chunk.EndRow+1, preview)
	}
}
