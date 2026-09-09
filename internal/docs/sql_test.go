package docs

import (
	"regexp"
	"testing"
)

func TestFindClosingParen_SingleLine(t *testing.T) {
	c := &SQLCollector{}
	lines := []string{"CREATE TABLE t (id INT);"}
	result := c.findClosingParen(lines, 1)

	if result != 1 {
		t.Errorf("expected 1, got %d", result)
	}
}

func TestFindClosingParen_MultiLine(t *testing.T) {
	c := &SQLCollector{}
	lines := []string{
		"CREATE TABLE t (",
		"  id INT,",
		"  name TEXT",
		");",
	}
	result := c.findClosingParen(lines, 1)

	if result != 4 {
		t.Errorf("expected 4, got %d", result)
	}
}

func TestFindClosingParen_Nested(t *testing.T) {
	c := &SQLCollector{}
	lines := []string{
		"CREATE TABLE t (",
		"  id INT CHECK (x > 0),",
		");",
	}
	result := c.findClosingParen(lines, 1)

	if result != 3 {
		t.Errorf("expected 3, got %d", result)
	}
}

func TestExtractRegexColumns_Standard(t *testing.T) {
	c := &SQLCollector{}
	lines := []string{"  id INTEGER PRIMARY KEY", "  name TEXT"}
	keywords := map[string]bool{
		"PRIMARY": true,
		"KEY":     true,
		"NOT":     true,
		"NULL":    true,
	}
	columnRegex := regexp.MustCompile(`^\s*[` + "`" + `"]?(\w+)[` + "`" + `"]?\s+(\w+)`)

	result := c.extractRegexColumns(lines, 1, 2, columnRegex, keywords)

	if len(result) != 2 {
		t.Fatalf("expected 2 columns, got %d", len(result))
	}

	if result[0] != "id: INTEGER" {
		t.Errorf("expected 'id: INTEGER', got %q", result[0])
	}
	if result[1] != "name: TEXT" {
		t.Errorf("expected 'name: TEXT', got %q", result[1])
	}
}

func TestExtractRegexColumns_KeywordFiltering(t *testing.T) {
	c := &SQLCollector{}
	lines := []string{"  PRIMARY KEY", "  id INT"}
	keywords := map[string]bool{
		"PRIMARY": true,
		"KEY":     true,
	}
	columnRegex := regexp.MustCompile(`^\s*[` + "`" + `"]?(\w+)[` + "`" + `"]?\s+(\w+)`)

	result := c.extractRegexColumns(lines, 1, 2, columnRegex, keywords)

	if len(result) != 1 {
		t.Fatalf("expected 1 column, got %d", len(result))
	}

	if result[0] != "id: INT" {
		t.Errorf("expected 'id: INT', got %q", result[0])
	}
}

func TestExtractRegexColumns_NoMatch(t *testing.T) {
	c := &SQLCollector{}
	lines := []string{"-- comment", ""}
	keywords := map[string]bool{}
	columnRegex := regexp.MustCompile(`^(\w+)\s+(\w+)`)

	result := c.extractRegexColumns(lines, 1, 2, columnRegex, keywords)

	if len(result) != 0 {
		t.Errorf("expected 0 columns, got %d", len(result))
	}
}

func TestCollectSQLForeignKeys_Single(t *testing.T) {
	c := &SQLCollector{}
	text := "FOREIGN KEY (user_id) REFERENCES users(id)"
	foreignKeyRegex := regexp.MustCompile(`FOREIGN KEY\s*\((\w+)\)\s*REFERENCES\s+(\w+)\((\w+)\)`)

	chunks := c.collectSQLForeignKeys("test.sql", text, foreignKeyRegex)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Metadata["schema_type"] != "foreign_key" {
		t.Errorf("expected schema_type 'foreign_key', got %q", chunks[0].Metadata["schema_type"])
	}
	if chunks[0].Metadata["from_column"] != "user_id" {
		t.Errorf("expected from_column 'user_id', got %q", chunks[0].Metadata["from_column"])
	}
	if chunks[0].Metadata["to_table"] != "users" {
		t.Errorf("expected to_table 'users', got %q", chunks[0].Metadata["to_table"])
	}
	if chunks[0].Metadata["to_column"] != "id" {
		t.Errorf("expected to_column 'id', got %q", chunks[0].Metadata["to_column"])
	}
}

func TestCollectSQLForeignKeys_Multiple(t *testing.T) {
	c := &SQLCollector{}
	text := "FOREIGN KEY (a) REFERENCES t1(x)\nFOREIGN KEY (b) REFERENCES t2(y)"
	foreignKeyRegex := regexp.MustCompile(`FOREIGN KEY\s*\((\w+)\)\s*REFERENCES\s+(\w+)\((\w+)\)`)

	chunks := c.collectSQLForeignKeys("test.sql", text, foreignKeyRegex)

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}
}

func TestCollectSQLForeignKeys_None(t *testing.T) {
	c := &SQLCollector{}
	text := "CREATE TABLE t (id INT);"
	foreignKeyRegex := regexp.MustCompile(`FOREIGN KEY\s*\((\w+)\)\s*REFERENCES\s+(\w+)\((\w+)\)`)

	chunks := c.collectSQLForeignKeys("test.sql", text, foreignKeyRegex)

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(chunks))
	}
}

func TestCollectSQLCreateTables_Single(t *testing.T) {
	c := &SQLCollector{}
	text := "CREATE TABLE t (id INT, name TEXT);\n"
	lines := []string{"CREATE TABLE t (id INT, name TEXT);"}
	createTableRegex := regexp.MustCompile(`(?i)CREATE TABLE\s+(?:IF NOT EXISTS\s+)?(\w+)\s*\(`)
	columnRegex := regexp.MustCompile(`^(\w+)\s+(\w+)`)
	keywords := map[string]bool{
		"PRIMARY": true,
		"KEY":     true,
		"FOREIGN": true,
	}

	chunks := c.collectSQLCreateTables("test.sql", text, lines, createTableRegex, columnRegex, keywords)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "t" {
		t.Errorf("expected name 't', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["schema_type"] != "table" {
		t.Errorf("expected schema_type 'table', got %q", chunks[0].Metadata["schema_type"])
	}
}

func TestCollectSQLCreateTables_Multiple(t *testing.T) {
	c := &SQLCollector{}
	text := "CREATE TABLE t1 (id INT);\nCREATE TABLE t2 (id INT);\n"
	lines := []string{"CREATE TABLE t1 (id INT);", "CREATE TABLE t2 (id INT);"}
	createTableRegex := regexp.MustCompile(`(?i)CREATE TABLE\s+(?:IF NOT EXISTS\s+)?(\w+)\s*\(`)
	columnRegex := regexp.MustCompile(`^(\w+)\s+(\w+)`)
	keywords := map[string]bool{}

	chunks := c.collectSQLCreateTables("test.sql", text, lines, createTableRegex, columnRegex, keywords)

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}
}

func TestCollectSQLCreateTables_KeywordsFiltered(t *testing.T) {
	c := &SQLCollector{}
	text := "CREATE TABLE t (PRIMARY KEY, id INT, FOREIGN KEY, name TEXT);\n"
	lines := []string{"CREATE TABLE t (PRIMARY KEY, id INT, FOREIGN KEY, name TEXT);"}
	createTableRegex := regexp.MustCompile(`(?i)CREATE TABLE\s+(?:IF NOT EXISTS\s+)?(\w+)\s*\(`)
	columnRegex := regexp.MustCompile(`^(\w+)\s+(\w+)`)
	keywords := map[string]bool{
		"PRIMARY": true,
		"KEY":     true,
		"FOREIGN": true,
	}

	chunks := c.collectSQLCreateTables("test.sql", text, lines, createTableRegex, columnRegex, keywords)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	// Content should not contain PRIMARY KEY or FOREIGN KEY
	content := chunks[0].Content
	if len(content) > 0 {
		// Check that keywords are filtered
		if containsKeyword(content, "PRIMARY KEY") {
			t.Error("content should not contain PRIMARY KEY")
		}
		if containsKeyword(content, "FOREIGN KEY") {
			t.Error("content should not contain FOREIGN KEY")
		}
	}
}

func containsKeyword(s, keyword string) bool {
	return len(s) >= len(keyword) && (s == keyword || len(s) > 0 && containsSubstring(s, keyword))
}

func containsSubstring(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestCollectSQLRegex_TablesAndFK(t *testing.T) {
	c := &SQLCollector{}
	content := []byte(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT);
CREATE TABLE posts (id INTEGER, user_id INTEGER, FOREIGN KEY (user_id) REFERENCES users(id));
`)

	chunks, err := c.Collect("schema.sql", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	tableCount := 0
	fkCount := 0
	for _, chunk := range chunks {
		if chunk.Metadata["schema_type"] == "table" {
			tableCount++
		}
		if chunk.Metadata["schema_type"] == "foreign_key" {
			fkCount++
		}
	}

	if tableCount != 2 {
		t.Errorf("expected 2 tables, got %d", tableCount)
	}
	if fkCount != 1 {
		t.Errorf("expected 1 foreign key, got %d", fkCount)
	}
}

func TestCollectSQLRegex_TablesOnly(t *testing.T) {
	c := &SQLCollector{}
	content := []byte(`CREATE TABLE items (id INT, name TEXT);
`)

	chunks, err := c.Collect("schema.sql", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	tableCount := 0
	for _, chunk := range chunks {
		if chunk.Metadata["schema_type"] == "table" {
			tableCount++
		}
	}

	if tableCount != 1 {
		t.Errorf("expected 1 table, got %d", tableCount)
	}
}

func TestCollectSQLRegex_IfNotExists(t *testing.T) {
	c := &SQLCollector{}
	content := []byte(`CREATE TABLE IF NOT EXISTS logs (id INT, msg TEXT);
`)

	chunks, err := c.Collect("schema.sql", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	tableCount := 0
	for _, chunk := range chunks {
		if chunk.Metadata["schema_type"] == "table" {
			tableCount++
		}
	}

	if tableCount != 1 {
		t.Errorf("expected 1 table, got %d", tableCount)
	}
}

func TestCollectPrisma_SingleModel(t *testing.T) {
	c := &SQLCollector{}
	content := []byte(`model User {
  id    Int    @id
  name  String
}
`)

	chunks, err := c.Collect("schema.prisma", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "User" {
		t.Errorf("expected name 'User', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["schema_type"] != "prisma_model" {
		t.Errorf("expected schema_type 'prisma_model', got %q", chunks[0].Metadata["schema_type"])
	}
}

func TestCollectPrisma_MultipleModels(t *testing.T) {
	c := &SQLCollector{}
	content := []byte(`model User {
  id Int @id
}

model Post {
  id Int @id
  userId Int
}
`)

	chunks, err := c.Collect("schema.prisma", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}

	if chunks[0].Name != "User" {
		t.Errorf("expected name 'User', got %q", chunks[0].Name)
	}
	if chunks[1].Name != "Post" {
		t.Errorf("expected name 'Post', got %q", chunks[1].Name)
	}
}

func TestCollectPrisma_NoModels(t *testing.T) {
	c := &SQLCollector{}
	content := []byte(`// just a comment
db = postgresql
`)

	chunks, err := c.Collect("schema.prisma", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(chunks))
	}
}

func TestMigrationOrder_Timestamp(t *testing.T) {
	order, ok := migrationOrder("20230101000000_create_users.sql")
	if !ok {
		t.Fatal("expected ok for timestamp migration")
	}
	if order != "20230101000000" {
		t.Errorf("order = %q, want 20230101000000", order)
	}
}

func TestMigrationOrder_Sequential(t *testing.T) {
	order, ok := migrationOrder("002_add_posts.sql")
	if !ok {
		t.Fatal("expected ok for sequential migration")
	}
	if order != "002" {
		t.Errorf("order = %q, want 002", order)
	}
}

func TestMigrationOrder_Versioned(t *testing.T) {
	order, ok := migrationOrder("V3__create_users.sql")
	if !ok {
		t.Fatal("expected ok for versioned migration")
	}
	if order != "3" {
		t.Errorf("order = %q, want 3", order)
	}
}

func TestMigrationOrder_NonMigration(t *testing.T) {
	if order, ok := migrationOrder("schema.sql"); ok {
		t.Errorf("expected ok=false for schema.sql, got %q", order)
	}
	if order, ok := migrationOrder("indexes.sql"); ok {
		t.Errorf("expected ok=false for indexes.sql, got %q", order)
	}
}

func TestCollectSQL_MigrationOrderMetadata(t *testing.T) {
	c := &SQLCollector{}
	content := []byte("CREATE TABLE users (id INT PRIMARY KEY, name TEXT);\n")
	chunks, err := c.Collect("20230101000000_create_users.sql", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(chunks) == 0 {
		t.Fatal("expected at least 1 chunk")
	}
	for _, chunk := range chunks {
		if chunk.Metadata["migration_order"] != "20230101000000" {
			t.Errorf("migration_order = %q, want 20230101000000", chunk.Metadata["migration_order"])
		}
	}
}
