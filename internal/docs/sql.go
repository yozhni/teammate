package docs

import (
	"path/filepath"
	"regexp"
	"strings"

	gts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

func init() {
	Register(&SQLCollector{})
}

// SQLCollector extracts table schemas, migrations, and relationships
// from SQL and Prisma schema files using gotreesitter SQL grammar.
type SQLCollector struct{}

// Name returns the collector identifier for SQL files.
func (c *SQLCollector) Name() string { return "sql" }

// Extensions returns the file extensions handled by the SQL collector.
func (c *SQLCollector) Extensions() []string { return []string{".sql", ".prisma"} }

var (
	prismaModelRegex = regexp.MustCompile(`^model\s+(\w+)`)
	prismaFieldRegex = regexp.MustCompile(`^\s+(\w+)\s+(\S+)`)
)

// Collect extracts schema information from SQL and Prisma files.
func (c *SQLCollector) Collect(path string, content []byte) ([]DocChunk, error) {
	var chunks []DocChunk
	if strings.HasSuffix(path, ".prisma") {
		chunks = c.collectPrisma(path, content)
	} else {
		var err error
		chunks, err = c.collectSQL(path, content)
		if err != nil {
			return chunks, err
		}
	}
	if order, ok := migrationOrder(filepath.Base(path)); ok {
		for i := range chunks {
			if chunks[i].Metadata == nil {
				chunks[i].Metadata = make(map[string]string)
			}
			chunks[i].Metadata["migration_order"] = order
		}
	}
	return chunks, nil
}

// migrationOrder extracts a migration order number from a migration filename.
// It recognizes timestamp prefixes (e.g. 20230101000000_create_users.sql),
// sequential prefixes (e.g. 001_create_users.sql), and Flyway/Prisma-style
// versioned names (e.g. V1__create_users.sql). Returns ok=false when the file
// is not recognizably a migration.
func migrationOrder(base string) (string, bool) {
	if m := migrationTimestampRegex.FindStringSubmatch(base); m != nil {
		return m[1], true
	}
	if m := migrationSeqRegex.FindStringSubmatch(base); m != nil {
		return m[1], true
	}
	if m := migrationVersionRegex.FindStringSubmatch(base); m != nil {
		return m[1], true
	}
	return "", false
}

// Migration filename patterns.
var (
	migrationTimestampRegex = regexp.MustCompile(`^(\d{14})[_a-zA-Z0-9-]+\.sql$`)
	migrationSeqRegex       = regexp.MustCompile(`^(\d{3})[_a-zA-Z0-9-]+\.sql$`)
	migrationVersionRegex   = regexp.MustCompile(`^V(\d+)__[a-zA-Z0-9_-]+\.sql$`)
)

func (c *SQLCollector) collectSQL(path string, content []byte) ([]DocChunk, error) {
	// Detect SQL language
	entry := grammars.DetectLanguage("schema.sql")
	if entry == nil {
		// Fallback to regex if SQL grammar not available
		return c.collectSQLRegex(path, content)
	}

	lang := entry.Language()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(content)
	if err != nil {
		return c.collectSQLRegex(path, content)
	}

	var chunks []DocChunk
	root := tree.RootNode()
	c.walkSQLNode(root, lang, content, path, &chunks)

	return chunks, nil
}

func (c *SQLCollector) walkSQLNode(node *gts.Node, lang *gts.Language, content []byte, path string, chunks *[]DocChunk) {
	nodeType := node.Type(lang)

	switch nodeType {
	case "create_table_statement":
		chunk := c.extractCreateTable(node, lang, content, path)
		if chunk != nil {
			*chunks = append(*chunks, *chunk)
		}
	case "alter_table_statement":
		chunk := c.extractAlterTable(node, lang, content, path)
		if chunk != nil {
			*chunks = append(*chunks, *chunk)
		}
	case "foreign_key":
		chunk := c.extractForeignKey(node, lang, content, path)
		if chunk != nil {
			*chunks = append(*chunks, *chunk)
		}
	}

	// Recurse into child nodes
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		c.walkSQLNode(child, lang, content, path, chunks)
	}
}

func (c *SQLCollector) extractCreateTable(node *gts.Node, lang *gts.Language, content []byte, path string) *DocChunk {
	tableName := ""
	var columns []string

	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		childType := child.Type(lang)

		if childType == "table_reference" || childType == "identifier" {
			if tableName == "" {
				tableName = child.Text(content)
			}
		}

		if childType == "column_definitions" || childType == "table_element_list" || childType == "parenthesized_list" {
			columns = c.extractColumns(child, lang, content)
		}
	}

	if tableName == "" {
		return nil
	}

	startLine := int(node.StartPoint().Row) + 1
	endLine := int(node.EndPoint().Row) + 1

	return &DocChunk{
		Source:    path,
		ChunkType: "doc_schema",
		Name:      tableName,
		Content:   strings.Join(columns, "\n"),
		LineStart: startLine,
		LineEnd:   endLine,
		Metadata: map[string]string{
			"schema_type": "table",
			"columns":     strings.Join(columns, ", "),
		},
	}
}

func (c *SQLCollector) extractColumns(node *gts.Node, lang *gts.Language, content []byte) []string {
	var columns []string

	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		childType := child.Type(lang)

		if childType == "column_definition" || childType == "column" || childType == "identifier" {
			colName, colType := c.extractColumnInfo(child, lang, content)
			if colName != "" && colType != "" {
				columns = append(columns, colName+": "+colType)
			} else if colName != "" {
				columns = append(columns, colName)
			}
		}
	}

	return columns
}

func (c *SQLCollector) extractColumnInfo(child *gts.Node, lang *gts.Language, content []byte) (string, string) {
	colName := ""
	colType := ""

	for j := 0; j < child.ChildCount(); j++ {
		grandchild := child.Child(j)
		gcType := grandchild.Type(lang)

		if gcType == "identifier" || gcType == "column_name" {
			colName = grandchild.Text(content)
		}
		if gcType == "type" || gcType == "data_type" || gcType == "primitive_type" {
			colType = grandchild.Text(content)
		}
	}

	return colName, colType
}

func (c *SQLCollector) extractAlterTable(node *gts.Node, lang *gts.Language, content []byte, path string) *DocChunk {
	tableName := ""

	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		childType := child.Type(lang)

		if childType == "table_reference" || childType == "identifier" {
			tableName = child.Text(content)
			break
		}
	}

	if tableName == "" {
		return nil
	}

	startLine := int(node.StartPoint().Row) + 1
	endLine := int(node.EndPoint().Row) + 1
	nodeContent := node.Text(content)

	return &DocChunk{
		Source:    path,
		ChunkType: "doc_schema",
		Name:      "ALTER " + tableName,
		Content:   nodeContent,
		LineStart: startLine,
		LineEnd:   endLine,
		Metadata: map[string]string{
			"schema_type": "alter_table",
		},
	}
}

func (c *SQLCollector) extractForeignKey(node *gts.Node, lang *gts.Language, content []byte, path string) *DocChunk {
	fromCol, toTable, toCol := c.parseForeignKeyParts(node, lang, content)

	if fromCol == "" || toTable == "" {
		return nil
	}

	startLine := int(node.StartPoint().Row) + 1
	endLine := int(node.EndPoint().Row) + 1

	return &DocChunk{
		Source:    path,
		ChunkType: "doc_schema",
		Name:      fromCol + " -> " + toTable,
		Content:   "FOREIGN KEY (" + fromCol + ") REFERENCES " + toTable + "(" + toCol + ")",
		LineStart: startLine,
		LineEnd:   endLine,
		Metadata: map[string]string{
			"schema_type": "foreign_key",
			"from_column": fromCol,
			"to_table":    toTable,
			"to_column":   toCol,
		},
	}
}

func (c *SQLCollector) parseForeignKeyParts(node *gts.Node, lang *gts.Language, content []byte) (string, string, string) {
	fromCol := ""
	toTable := ""
	toCol := ""

	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		childType := child.Type(lang)

		if childType == "identifier" && fromCol == "" {
			fromCol = child.Text(content)
		}

		if childType == "references_constraint" {
			toTable, toCol = c.parseReferencesConstraint(child, lang, content)
		}
	}

	return fromCol, toTable, toCol
}

func (c *SQLCollector) parseReferencesConstraint(child *gts.Node, lang *gts.Language, content []byte) (string, string) {
	toTable := ""
	toCol := ""

	for j := 0; j < child.ChildCount(); j++ {
		refChild := child.Child(j)
		refType := refChild.Type(lang)
		if refType == "identifier" {
			if toTable == "" {
				toTable = refChild.Text(content)
			} else {
				toCol = refChild.Text(content)
			}
		}
	}

	return toTable, toCol
}

func (c *SQLCollector) collectPrisma(path string, content []byte) []DocChunk {
	var chunks []DocChunk
	lines := strings.Split(string(content), "\n")

	for i, line := range lines {
		if m := prismaModelRegex.FindStringSubmatch(line); m != nil {
			modelName := m[1]
			endLine := i + 1
			var fields []string

			for j := i + 1; j < len(lines); j++ {
				trimmed := strings.TrimSpace(lines[j])
				if trimmed == "}" {
					endLine = j + 1
					break
				}
				if fm := prismaFieldRegex.FindStringSubmatch(lines[j]); fm != nil {
					fields = append(fields, fm[1]+": "+fm[2])
				}
			}

			chunks = append(chunks, DocChunk{
				Source:    path,
				ChunkType: "doc_schema",
				Name:      modelName,
				Content:   strings.Join(fields, "\n"),
				LineStart: i + 1,
				LineEnd:   endLine,
				Metadata: map[string]string{
					"schema_type": "prisma_model",
				},
			})
		}
	}

	return chunks
}

// collectSQLRegex is a fallback regex-based collector for when gotreesitter SQL grammar is not available.
func (c *SQLCollector) collectSQLRegex(path string, content []byte) ([]DocChunk, error) {
	chunks := make([]DocChunk, 0, 8)
	text := string(content)
	lines := strings.Split(text, "\n")

	createTableRegex := regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?[` + "`" + `"]?(\w+)[` + "`" + `"]?`)
	foreignKeyRegex := regexp.MustCompile(`(?i)FOREIGN\s+KEY\s*\((\w+)\)\s*REFERENCES\s+(\w+)\((\w+)\)`)
	columnRegex := regexp.MustCompile(`^\s*[` + "`" + `"]?(\w+)[` + "`" + `"]?\s+(\w+)`)
	keywords := map[string]bool{
		"PRIMARY": true, "KEY": true, "FOREIGN": true, "REFERENCES": true,
		"NOT": true, "NULL": true, "DEFAULT": true, "UNIQUE": true,
		"INDEX": true, "CONSTRAINT": true, "CHECK": true,
	}

	chunks = append(chunks, c.collectSQLCreateTables(path, text, lines, createTableRegex, columnRegex, keywords)...)
	chunks = append(chunks, c.collectSQLForeignKeys(path, text, foreignKeyRegex)...)

	return chunks, nil
}

func (c *SQLCollector) collectSQLCreateTables(path, text string, lines []string, createTableRegex, columnRegex *regexp.Regexp, keywords map[string]bool) []DocChunk {
	chunks := make([]DocChunk, 0, 4)

	for _, match := range createTableRegex.FindAllStringSubmatchIndex(text, -1) {
		tableName := text[match[2]:match[3]]
		startLine := strings.Count(text[:match[0]], "\n") + 1
		endLine := c.findClosingParen(lines, startLine)

		columns := c.extractRegexColumns(lines, startLine, endLine, columnRegex, keywords)

		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: "doc_schema",
			Name:      tableName,
			Content:   strings.Join(columns, "\n"),
			LineStart: startLine,
			LineEnd:   endLine,
			Metadata: map[string]string{
				"schema_type": "table",
				"columns":     strings.Join(columns, ", "),
			},
		})
	}

	return chunks
}

func (c *SQLCollector) findClosingParen(lines []string, startLine int) int {
	endLine := startLine
	depth := 0
	for i := startLine - 1; i < len(lines); i++ {
		for _, ch := range lines[i] {
			switch ch {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					endLine = i + 1
				}
			}
		}
		if depth == 0 && i > startLine-1 {
			break
		}
	}
	return endLine
}

func (c *SQLCollector) extractRegexColumns(lines []string, startLine, endLine int, columnRegex *regexp.Regexp, keywords map[string]bool) []string {
	var columns []string
	for i := startLine - 1; i < endLine && i < len(lines); i++ {
		if m := columnRegex.FindStringSubmatch(lines[i]); m != nil {
			colName := m[1]
			colType := m[2]
			if !keywords[strings.ToUpper(colName)] {
				columns = append(columns, colName+": "+colType)
			}
		}
	}
	return columns
}

func (c *SQLCollector) collectSQLForeignKeys(path, text string, foreignKeyRegex *regexp.Regexp) []DocChunk {
	chunks := make([]DocChunk, 0, 4)

	for _, match := range foreignKeyRegex.FindAllStringSubmatch(text, -1) {
		chunks = append(chunks, DocChunk{
			Source:    path,
			ChunkType: "doc_schema",
			Name:      match[1] + " -> " + match[2] + "." + match[3],
			Content:   "FOREIGN KEY (" + match[1] + ") REFERENCES " + match[2] + "(" + match[3] + ")",
			LineStart: 0,
			LineEnd:   0,
			Metadata: map[string]string{
				"schema_type": "foreign_key",
				"from_column": match[1],
				"to_table":    match[2],
				"to_column":   match[3],
			},
		})
	}

	return chunks
}
