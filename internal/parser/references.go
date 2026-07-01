package parser

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

type ReferenceKind string

const (
	RefCall      ReferenceKind = "call"
	RefImport    ReferenceKind = "import"
	RefType      ReferenceKind = "type"
	RefPackage   ReferenceKind = "package"
)

type Reference struct {
	Kind       ReferenceKind
	Name       string
	FilePath   string
	StartLine  int
	EndLine    int
	IsExternal bool
}

func extractCallName(node *gts.Node, src []byte, lang *gts.Language) string {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		childType := child.Type(lang)
		if strings.Contains(childType, "call") || strings.Contains(childType, "selector") {
			return child.Text(src)
		}
		if strings.Contains(childType, "identifier") {
			return child.Text(src)
		}
	}
	return ""
}

func extractImportPath(node *gts.Node, src []byte, lang *gts.Language) string {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		childType := child.Type(lang)
		if strings.Contains(childType, "string") || strings.Contains(childType, "interpreted_string") {
			text := child.Text(src)
			return strings.Trim(text, "\"'")
		}
	}
	return ""
}

func extractTypeName(node *gts.Node, src []byte, lang *gts.Language) string {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		childType := child.Type(lang)
		if strings.Contains(childType, "type_identifier") || strings.Contains(childType, "type_name") {
			return child.Text(src)
		}
		if strings.Contains(childType, "identifier") || strings.Contains(childType, "name") {
			return child.Text(src)
		}
	}
	return ""
}

func ExtractReferences(tree *gts.Tree, src []byte, lang *gts.Language, filePath string) []Reference {
	root := tree.RootNode()
	var refs []Reference

	var walkNode func(node *gts.Node)
	walkNode = func(node *gts.Node) {
		if node == nil {
			return
		}

		nodeType := node.Type(lang)
		startLine := int(node.StartPoint().Row) + 1
		endLine := int(node.EndPoint().Row) + 1

		if strings.Contains(nodeType, "call_expression") || strings.Contains(nodeType, "call") {
			name := extractCallName(node, src, lang)
			if name != "" {
				isExternal := strings.Contains(name, ".")
				refs = append(refs, Reference{
					Kind:       RefCall,
					Name:       name,
					FilePath:   filePath,
					StartLine:  startLine,
					EndLine:    endLine,
					IsExternal: isExternal,
				})
			}
		}

		if strings.Contains(nodeType, "import_declaration") || strings.Contains(nodeType, "import") {
			path := extractImportPath(node, src, lang)
			if path != "" {
				isExternal := strings.Contains(path, ".")
				refs = append(refs, Reference{
					Kind:       RefImport,
					Name:       path,
					FilePath:   filePath,
					StartLine:  startLine,
					EndLine:    endLine,
					IsExternal: isExternal,
				})
			}
		}

		if strings.Contains(nodeType, "type_declaration") || strings.Contains(nodeType, "type_spec") {
			name := extractTypeName(node, src, lang)
			if name != "" {
				refs = append(refs, Reference{
					Kind:       RefType,
					Name:       name,
					FilePath:   filePath,
					StartLine:  startLine,
					EndLine:    endLine,
					IsExternal: false,
				})
			}
		}

		for i := 0; i < node.ChildCount(); i++ {
			walkNode(node.Child(i))
		}
	}

	walkNode(root)
	return refs
}

func ExtractReferencesFromChunks(chunks []Chunk, src []byte, lang *gts.Language, filePath string) []Reference {
	var refs []Reference

	for _, chunk := range chunks {
		switch chunk.Type {
		case ChunkImport:
			refs = append(refs, Reference{
				Kind:       RefImport,
				Name:       chunk.Name,
				FilePath:   filePath,
				StartLine:  chunk.StartRow + 1,
				EndLine:    chunk.EndRow + 1,
				IsExternal: strings.Contains(chunk.Name, "."),
			})
		case ChunkFunction, ChunkTypeDecl:
			refs = append(refs, Reference{
				Kind:       RefType,
				Name:       chunk.Name,
				FilePath:   filePath,
				StartLine:  chunk.StartRow + 1,
				EndLine:    chunk.EndRow + 1,
				IsExternal: false,
			})
		}
	}

	return refs
}
