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
	Type      ChunkType
	Name      string
	StartRow  int
	EndRow    int
	StartByte uint32
	EndByte   uint32
}

var chunkPatterns = map[string]ChunkType{
	"function":       ChunkFunction,
	"func":           ChunkFunction,
	"method":         ChunkFunction,
	"class":          ChunkTypeDecl,
	"type":           ChunkTypeDecl,
	"struct":         ChunkTypeDecl,
	"interface":      ChunkTypeDecl,
	"import":         ChunkImport,
	"use_declaration": ChunkImport,
	"var":            ChunkVariable,
	"let":            ChunkVariable,
	"const":          ChunkVariable,
	"assignment":     ChunkVariable,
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
