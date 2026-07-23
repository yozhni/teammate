package docs

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

func init() {
	Register(&MarkdownCollector{})
}

// MarkdownCollector extracts headings, code blocks, and inline code
// references from Markdown files using goldmark AST parser.
type MarkdownCollector struct{}

func (c *MarkdownCollector) Name() string       { return "markdown" }
func (c *MarkdownCollector) Extensions() []string { return []string{".md"} }

var mdParser = goldmark.New()

func (c *MarkdownCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	reader := text.NewReader(content)
	doc := mdParser.Parser().Parse(reader)
	var chunks []DocChunk

	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch node := n.(type) {
		case *ast.Heading:
			title := extractText(node, content)
			level := node.Level
			startLine, endLine := getLineRange(node, content)
			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_markdown",
				Name:      title,
				Content:   title,
				LineStart: startLine,
				LineEnd:   endLine,
				Metadata: map[string]string{
					"section_type": "heading",
					"level":        strings.Repeat("#", level),
				},
			})

		case *ast.FencedCodeBlock:
			lang := ""
			if info := node.Info; info != nil {
				lang = string(info.Text(content))
			}
			code := extractCodeBlock(node, content)
			startLine, endLine := getLineRange(node, content)

			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_markdown",
				Name:      "code_block",
				Content:   code,
				LineStart: startLine,
				LineEnd:   endLine,
				Metadata: map[string]string{
					"section_type": "code_block",
					"language":     lang,
				},
			})

		case *ast.CodeSpan:
			ref := extractText(node, content)
			if len(ref) >= 2 {
				startLine, endLine := getLineRange(node, content)
				chunks = append(chunks, DocChunk{
					Source:    path,
					ChunkType: "doc_markdown",
					Name:      ref,
					Content:   ref,
					LineStart: startLine,
					LineEnd:   endLine,
					Metadata: map[string]string{
						"section_type": "reference",
					},
				})
			}
		}

		return ast.WalkContinue, nil
	})

	return chunks, nil
}

func extractText(n ast.Node, source []byte) string {
	var buf bytes.Buffer
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		if textNode, ok := child.(*ast.Text); ok {
			buf.Write(textNode.Text(source))
		}
	}
	return strings.TrimSpace(buf.String())
}

func extractCodeBlock(n *ast.FencedCodeBlock, source []byte) string {
	var buf bytes.Buffer
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		segment := lines.At(i)
		buf.Write(segment.Value(source))
	}
	return buf.String()
}

func getLineRange(n ast.Node, source []byte) (int, int) {
	var lines *text.Segments

	switch node := n.(type) {
	case *ast.Heading:
		lines = node.Lines()
	case *ast.FencedCodeBlock:
		lines = node.Lines()
	case *ast.CodeBlock:
		lines = node.Lines()
	case *ast.Paragraph:
		lines = node.Lines()
	}

	if lines != nil && lines.Len() > 0 {
		startByte := lines.At(0).Start
		endByte := lines.At(lines.Len() - 1).Stop
		startLine := bytes.Count(source[:startByte], []byte("\n")) + 1
		endLine := bytes.Count(source[:endByte], []byte("\n")) + 1
		return startLine, endLine
	}
	return 0, 0
}
