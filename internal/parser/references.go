package parser

import (
	"go/types"
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// ReferenceKind represents the type of reference found in source code.
type ReferenceKind string

// Reference kind constants.
const (
	RefCall    ReferenceKind = "call"
	RefImport  ReferenceKind = "import"
	RefType    ReferenceKind = "type"
	RefPackage ReferenceKind = "package"
)

// Reference represents a reference found in source code, such as a call, import, or type usage.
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
		if strings.Contains(childType, "call") || strings.Contains(childType, "selector") || strings.Contains(childType, "member_expression") {
			return child.Text(src)
		}
		if strings.Contains(childType, "identifier") {
			return child.Text(src)
		}
	}
	return ""
}

// isBuiltin returns true if name is a Go predeclared function (len, append, make, etc.).
func isBuiltin(name string) bool {
	obj := types.Universe.Lookup(name)
	return obj != nil && obj.Parent() == types.Universe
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

// ExtractReferences walks the AST tree and extracts all references (calls, imports, types) found.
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

		if ref, ok := tryExtractCallRef(node, nodeType, src, lang, filePath, startLine, endLine); ok {
			refs = append(refs, ref)
		}
		if ref, ok := tryExtractImportRef(node, nodeType, src, lang, filePath, startLine, endLine); ok {
			refs = append(refs, ref)
		}
		if ref, ok := tryExtractTypeRef(node, nodeType, src, lang, filePath, startLine, endLine); ok {
			refs = append(refs, ref)
		}

		for i := 0; i < node.ChildCount(); i++ {
			walkNode(node.Child(i))
		}
	}

	walkNode(root)
	return refs
}

func tryExtractCallRef(node *gts.Node, nodeType string, src []byte, lang *gts.Language, filePath string, startLine, endLine int) (Reference, bool) {
	if !strings.Contains(nodeType, "call_expression") && !strings.Contains(nodeType, "call") {
		return Reference{}, false
	}
	name := extractCallName(node, src, lang)
	if name == "" {
		return Reference{}, false
	}
	return Reference{
		Kind:       RefCall,
		Name:       name,
		FilePath:   filePath,
		StartLine:  startLine,
		EndLine:    endLine,
		IsExternal: strings.Contains(name, ".") || isBuiltin(name),
	}, true
}

func tryExtractImportRef(node *gts.Node, nodeType string, src []byte, lang *gts.Language, filePath string, startLine, endLine int) (Reference, bool) {
	if !strings.Contains(nodeType, "import_declaration") && !strings.Contains(nodeType, "import") {
		return Reference{}, false
	}
	path := extractImportPath(node, src, lang)
	if path == "" {
		return Reference{}, false
	}
	return Reference{
		Kind:       RefImport,
		Name:       path,
		FilePath:   filePath,
		StartLine:  startLine,
		EndLine:    endLine,
		IsExternal: strings.Contains(path, "."),
	}, true
}

func tryExtractTypeRef(node *gts.Node, nodeType string, src []byte, lang *gts.Language, filePath string, startLine, endLine int) (Reference, bool) {
	if !strings.Contains(nodeType, "type_declaration") && !strings.Contains(nodeType, "type_spec") {
		return Reference{}, false
	}
	name := extractTypeName(node, src, lang)
	if name == "" {
		return Reference{}, false
	}
	return Reference{
		Kind:       RefType,
		Name:       name,
		FilePath:   filePath,
		StartLine:  startLine,
		EndLine:    endLine,
		IsExternal: false,
	}, true
}

// ExtractReferencesFromChunks extracts references from pre-parsed chunks of source code.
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
