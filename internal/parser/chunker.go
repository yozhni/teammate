package parser

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// ChunkType represents the type of code chunk extracted from the AST.
type ChunkType string

// Chunk type constants.
const (
	ChunkFunction ChunkType = "function"
	ChunkTypeDecl ChunkType = "type"
	ChunkImport   ChunkType = "import"
	ChunkVariable ChunkType = "variable"
	ChunkConstant ChunkType = "constant"
)

// Chunk represents a code chunk extracted from the AST with its type, name, and position.
type Chunk struct {
	Type      ChunkType
	Name      string
	StartRow  int
	EndRow    int
	StartByte uint32
	EndByte   uint32
}

var chunkPatterns = map[string]ChunkType{
	"function":        ChunkFunction,
	"func":            ChunkFunction,
	"method":          ChunkFunction,
	"class":           ChunkTypeDecl,
	"type":            ChunkTypeDecl,
	"struct":          ChunkTypeDecl,
	"interface":       ChunkTypeDecl,
	"import":          ChunkImport,
	"use_declaration": ChunkImport,
	"var":             ChunkVariable,
	"let":             ChunkVariable,
	"const":           ChunkVariable,
	"assignment":      ChunkVariable,
}

func classifyNodeType(nodeType string) ChunkType {
	for pattern, chunkType := range chunkPatterns {
		if strings.Contains(nodeType, pattern) {
			return chunkType
		}
	}
	return ""
}

func extractName(node *gts.Node, src []byte, lang *gts.Language) string {
	if name := extractNameFromDirectChildren(node, src, lang); name != "" {
		return name
	}
	return extractNameFromGrandchildren(node, src, lang)
}

func extractNameFromDirectChildren(node *gts.Node, src []byte, lang *gts.Language) string {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		childType := child.Type(lang)
		if strings.Contains(childType, "identifier") || strings.Contains(childType, "name") {
			return child.Text(src)
		}
	}
	return ""
}

func extractNameFromGrandchildren(node *gts.Node, src []byte, lang *gts.Language) string {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		for j := 0; j < child.ChildCount(); j++ {
			grandchild := child.Child(j)
			if grandchild == nil {
				continue
			}
			gcType := grandchild.Type(lang)
			if strings.Contains(gcType, "identifier") || strings.Contains(gcType, "name") {
				return grandchild.Text(src)
			}
		}
	}
	return ""
}

// ExtractChunks extracts code chunks from the AST tree, including doc comments where present.
func ExtractChunks(tree *gts.Tree, src []byte, lang *gts.Language) []Chunk {
	root := tree.RootNode()
	var chunks []Chunk

	for i := 0; i < root.ChildCount(); i++ {
		child := root.Child(i)
		if child == nil {
			continue
		}
		nodeType := child.Type(lang)
		chunkType := classifyNodeType(nodeType)

		if chunkType != "" {
			startByte, startRow, found := collectDocComments(root, i, lang)
			if !found {
				startByte = child.StartByte()
				startRow = int(child.StartPoint().Row)
			}

			chunks = append(chunks, Chunk{
				Type:      chunkType,
				Name:      extractName(child, src, lang),
				StartRow:  startRow,
				EndRow:    int(child.EndPoint().Row),
				StartByte: startByte,
				EndByte:   child.EndByte(),
			})
		}
		if strings.Contains(nodeType, "class") {
			chunks = appendClassMethods(chunks, child, src, lang)
		}
	}

	return chunks
}

// appendClassMethods adds class methods (nested declarations) as function
// chunks. Tree-sitter wraps class methods in a class body, so the root-level
// walk above never sees them.
func appendClassMethods(chunks []Chunk, node *gts.Node, src []byte, lang *gts.Language) []Chunk {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		childType := child.Type(lang)
		if classifyNodeType(childType) == ChunkFunction && strings.Contains(childType, "method") {
			chunks = append(chunks, Chunk{
				Type:      ChunkFunction,
				Name:      extractName(child, src, lang),
				StartRow:  int(child.StartPoint().Row),
				EndRow:    int(child.EndPoint().Row),
				StartByte: child.StartByte(),
				EndByte:   child.EndByte(),
			})
			continue
		}
		if strings.Contains(childType, "body") {
			chunks = appendClassMethods(chunks, child, src, lang)
		}
	}
	return chunks
}

func collectDocComments(root *gts.Node, childIndex int, lang *gts.Language) (uint32, int, bool) {
	startByte := uint32(0)
	startRow := 0
	found := false

	for j := childIndex - 1; j >= 0; j-- {
		prev := root.Child(j)
		if prev == nil {
			break
		}
		prevType := prev.Type(lang)
		if prevType == "comment" || prevType == "line_comment" || prevType == "block_comment" || strings.Contains(prevType, "comment") {
			startByte = prev.StartByte()
			startRow = int(prev.StartPoint().Row)
			found = true
		} else {
			break
		}
	}

	return startByte, startRow, found
}
