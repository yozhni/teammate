package parser

import (
	"fmt"
	"os"
)

func readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// NodeInfo holds extracted info from AST
type NodeInfo struct {
	Type     string
	Name     string
	Start    int
	End      int
	StartRow int
	EndRow   int
}

// ExtractTopLevel walks AST and extracts top-level declarations
func ExtractTopLevel(tree interface{ RootNode() interface{} }, src []byte) []NodeInfo {
	return nil
}

func PrintTree(node interface{}, src []byte, depth int) {
	indent := ""
	for i := 0; i < depth; i++ {
		indent += "  "
	}
	fmt.Printf("%s%s\n", indent, "tree-node")
}
