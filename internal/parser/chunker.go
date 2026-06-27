package parser

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

type ChunkType string

const (
	ChunkFunction  ChunkType = "function"
	ChunkTypeDecl  ChunkType = "type"
	ChunkImport    ChunkType = "import"
	ChunkVariable  ChunkType = "variable"
	ChunkConstant  ChunkType = "constant"
)

type Chunk struct {
	Type     ChunkType
	Name     string
	StartRow int
	EndRow   int
	StartByte uint32
	EndByte   uint32
}

func classifyNodeType(nodeType string) ChunkType {
	switch {
	case strings.Contains(nodeType, "function") || strings.Contains(nodeType, "func") ||
		strings.Contains(nodeType, "method"):
		return ChunkFunction
	case strings.Contains(nodeType, "class") || strings.Contains(nodeType, "type") ||
		strings.Contains(nodeType, "struct") || strings.Contains(nodeType, "interface"):
		return ChunkTypeDecl
	case strings.Contains(nodeType, "import") || strings.Contains(nodeType, "use_declaration"):
		return ChunkImport
	case strings.Contains(nodeType, "var") || strings.Contains(nodeType, "let") ||
		strings.Contains(nodeType, "const") || strings.Contains(nodeType, "assignment"):
		return ChunkVariable
	default:
		return ""
	}
}

func extractName(node *gts.Node, src []byte, lang *gts.Language) string {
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
			chunks = append(chunks, Chunk{
				Type:      chunkType,
				Name:      extractName(child, src, lang),
				StartRow:  int(child.StartPoint().Row),
				EndRow:    int(child.EndPoint().Row),
				StartByte: child.StartByte(),
				EndByte:   child.EndByte(),
			})
		}
	}

	return chunks
}
