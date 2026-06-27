package main

import (
	"fmt"
	"os"
	"time"

	"github.com/annagrigoryevaCT/teammate/internal/parser"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <file>\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Supports: .go, .py, .js, .ts, .rs, .java, and 200+ more languages\n")
		os.Exit(1)
	}

	path := os.Args[1]
	fmt.Printf("Parsing: %s\n\n", path)

	p := parser.New()

	start := time.Now()
	tree, src, lang, err := p.ParseFileAuto(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	parseTime := time.Since(start)

	fmt.Printf("Language: detected from extension\n")
	fmt.Printf("Parse time: %v\n", parseTime)
	fmt.Printf("Source size: %d bytes\n\n", len(src))

	root := tree.RootNode()
	fmt.Printf("Root type: %s\n", root.Type(lang))
	fmt.Printf("Children: %d\n\n", root.ChildCount())

	chunks := parser.ExtractChunks(tree, src, lang)

	fmt.Printf("Extracted %d chunks:\n\n", len(chunks))
	for _, c := range chunks {
		fmt.Printf("  %-12s %-20s lines %d-%d\n", c.Type, c.Name, c.StartRow+1, c.EndRow+1)
	}

	fmt.Println()
	if parseTime < 10*time.Millisecond {
		fmt.Println("✓ Parse time target met: <10ms")
	} else {
		fmt.Println("✗ Parse time target missed: >10ms")
	}
}
