package graph

import (
	"database/sql"
	"errors"
	"fmt"

	_ "github.com/glebarez/go-sqlite"
)

// NodeKind represents the type of a graph node.
// Values must match parser.ChunkType and parser.ReferenceKind strings.
// These are stored in SQLite — changing them requires a DB migration.
type NodeKind string

const (
	// NodeFunction represents a function node.
	NodeFunction NodeKind = "function"
	// NodeType represents a type declaration node.
	NodeType NodeKind = "type"
	// NodePackage represents a package node.
	NodePackage NodeKind = "package"
	// NodeImport represents an import node.
	NodeImport NodeKind = "import"
	// NodeConstant represents a constant declaration node.
	NodeConstant NodeKind = "constant"
	// NodeVariable represents a variable declaration node.
	NodeVariable NodeKind = "variable"
	// NodeBuiltin represents a Go built-in call (len, append, make, etc.).
	NodeBuiltin NodeKind = "builtin"
	// NodeReference represents a call site whose target declaration is not the
	// current file's declaration. It is a reference, not a definition, and
	// must never be reported as one.
	NodeReference NodeKind = "reference"
	// NodeModule represents a file as the source of top-level call sites that
	// have no enclosing declaration, such as JavaScript step callbacks.
	NodeModule NodeKind = "module"
)

// EdgeKind represents the type of a relationship between graph nodes.
type EdgeKind string

const (
	// EdgeCalls represents a function call relationship.
	EdgeCalls EdgeKind = "calls"
	// EdgeImports represents an import relationship.
	EdgeImports EdgeKind = "imports"
	// EdgeImplements represents an interface implementation relationship.
	EdgeImplements EdgeKind = "implements"
	// EdgeUses represents a general usage relationship.
	EdgeUses EdgeKind = "uses"
)

// Node represents a node in the code dependency graph.
type Node struct {
	ID         int64
	Name       string
	Kind       NodeKind
	FilePath   string
	StartLine  int
	EndLine    int
	Package    string
	IsExternal bool
}

// Edge represents a relationship between two nodes in the graph.
type Edge struct {
	ID         int64
	SourceID   int64
	TargetID   int64
	Kind       EdgeKind
	FilePath   string
	LineNumber int
}

// Package represents a Go package in the dependency graph.
type Package struct {
	ID         int64
	Name       string
	Version    string
	IsExternal bool
}

// Store provides persistence for the code dependency graph.
type Store struct {
	db *sql.DB
}

// CreateStore creates a new Store backed by a SQLite database at the given path.
func CreateStore(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if _, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return nil, errors.Join(fmt.Errorf("checkpoint database: %w", err), db.Close())
	}

	store := &Store{db: db}
	if err := store.migrate(); err != nil {
		return nil, errors.Join(fmt.Errorf("migrate database: %w", err), db.Close())
	}

	return store, nil
}

func (s *Store) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS packages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		version TEXT DEFAULT '',
		is_external BOOLEAN DEFAULT FALSE,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS nodes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		file_path TEXT NOT NULL,
		start_line INTEGER DEFAULT 0,
		end_line INTEGER DEFAULT 0,
		package TEXT DEFAULT '',
		is_external BOOLEAN DEFAULT FALSE,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(name, kind, file_path, start_line)
	);

	CREATE TABLE IF NOT EXISTS edges (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source_id INTEGER NOT NULL,
		target_id INTEGER NOT NULL,
		kind TEXT NOT NULL,
		file_path TEXT NOT NULL,
		line_number INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (source_id) REFERENCES nodes(id) ON DELETE CASCADE,
		FOREIGN KEY (target_id) REFERENCES nodes(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_nodes_name ON nodes(name);
	CREATE INDEX IF NOT EXISTS idx_nodes_kind ON nodes(kind);
	CREATE INDEX IF NOT EXISTS idx_nodes_package ON nodes(package);
	CREATE INDEX IF NOT EXISTS idx_edges_source ON edges(source_id);
	CREATE INDEX IF NOT EXISTS idx_edges_target ON edges(target_id);
	CREATE INDEX IF NOT EXISTS idx_edges_kind ON edges(kind);
	`

	_, err := s.db.Exec(schema)
	return err
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// UpsertPackage inserts or updates a package and returns its ID.
func (s *Store) UpsertPackage(name, version string, isExternal bool) (int64, error) {
	var id int64
	err := s.db.QueryRow(
		"SELECT id FROM packages WHERE name = ?",
		name,
	).Scan(&id)

	if err == sql.ErrNoRows {
		result, err := s.db.Exec(
			"INSERT INTO packages (name, version, is_external) VALUES (?, ?, ?)",
			name, version, isExternal,
		)
		if err != nil {
			return 0, fmt.Errorf("insert package: %w", err)
		}
		return result.LastInsertId()
	}

	if err != nil {
		return 0, fmt.Errorf("query package: %w", err)
	}

	_, err = s.db.Exec(
		"UPDATE packages SET version = ?, is_external = ? WHERE id = ?",
		version, isExternal, id,
	)
	if err != nil {
		return 0, fmt.Errorf("update package: %w", err)
	}

	return id, nil
}

// UpsertNode inserts or updates a node and returns its ID.
func (s *Store) UpsertNode(n *Node) (int64, error) {
	var id int64
	err := s.db.QueryRow(
		"SELECT id FROM nodes WHERE name = ? AND kind = ? AND file_path = ? AND start_line = ?",
		n.Name, n.Kind, n.FilePath, n.StartLine,
	).Scan(&id)

	if err == sql.ErrNoRows {
		result, err := s.db.Exec(
			`INSERT INTO nodes (name, kind, file_path, start_line, end_line, package, is_external)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			n.Name, n.Kind, n.FilePath, n.StartLine, n.EndLine, n.Package, n.IsExternal,
		)
		if err != nil {
			return 0, fmt.Errorf("insert node: %w", err)
		}
		return result.LastInsertId()
	}

	if err != nil {
		return 0, fmt.Errorf("query node: %w", err)
	}

	_, err = s.db.Exec(
		`UPDATE nodes SET end_line = ?, package = ?, is_external = ? WHERE id = ?`,
		n.EndLine, n.Package, n.IsExternal, id,
	)
	if err != nil {
		return 0, fmt.Errorf("update node: %w", err)
	}

	return id, nil
}

// UpsertEdge inserts or updates an edge and returns its ID.
func (s *Store) UpsertEdge(e *Edge) (int64, error) {
	var id int64
	err := s.db.QueryRow(
		"SELECT id FROM edges WHERE source_id = ? AND target_id = ? AND kind = ?",
		e.SourceID, e.TargetID, e.Kind,
	).Scan(&id)

	if err == sql.ErrNoRows {
		result, err := s.db.Exec(
			`INSERT INTO edges (source_id, target_id, kind, file_path, line_number)
			 VALUES (?, ?, ?, ?, ?)`,
			e.SourceID, e.TargetID, e.Kind, e.FilePath, e.LineNumber,
		)
		if err != nil {
			return 0, fmt.Errorf("insert edge: %w", err)
		}
		return result.LastInsertId()
	}

	if err != nil {
		return 0, fmt.Errorf("query edge: %w", err)
	}

	return id, nil
}

// GetNodeByID retrieves a node by its database ID.
func (s *Store) GetNodeByID(id int64) (*Node, error) {
	n := &Node{}
	err := s.db.QueryRow(
		"SELECT id, name, kind, file_path, start_line, end_line, package, is_external FROM nodes WHERE id = ?",
		id,
	).Scan(&n.ID, &n.Name, &n.Kind, &n.FilePath, &n.StartLine, &n.EndLine, &n.Package, &n.IsExternal)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("node not found: %d", id)
	}
	if err != nil {
		return nil, fmt.Errorf("get node: %w", err)
	}

	return n, nil
}

// FindNodesByName returns all nodes matching the given name.
func (s *Store) FindNodesByName(name string) ([]*Node, error) {
	rows, err := s.db.Query(
		"SELECT id, name, kind, file_path, start_line, end_line, package, is_external FROM nodes WHERE name = ?",
		name,
	)
	if err != nil {
		return nil, fmt.Errorf("query nodes: %w", err)
	}
	defer rows.Close()

	var nodes []*Node
	for rows.Next() {
		n := &Node{}
		if err := rows.Scan(&n.ID, &n.Name, &n.Kind, &n.FilePath, &n.StartLine, &n.EndLine, &n.Package, &n.IsExternal); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}

	return nodes, nil
}

// FindNodesByKind returns all nodes of the given kind.
func (s *Store) FindNodesByKind(kind NodeKind) ([]*Node, error) {
	rows, err := s.db.Query(
		"SELECT id, name, kind, file_path, start_line, end_line, package, is_external FROM nodes WHERE kind = ?",
		kind,
	)
	if err != nil {
		return nil, fmt.Errorf("query nodes: %w", err)
	}
	defer rows.Close()

	var nodes []*Node
	for rows.Next() {
		n := &Node{}
		if err := rows.Scan(&n.ID, &n.Name, &n.Kind, &n.FilePath, &n.StartLine, &n.EndLine, &n.Package, &n.IsExternal); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}

	return nodes, nil
}

// FindNodesByKinds returns all nodes matching any of the given kinds.
func (s *Store) FindNodesByKinds(kinds []NodeKind) ([]*Node, error) {
	if len(kinds) == 0 {
		return nil, nil
	}

	query := "SELECT id, name, kind, file_path, start_line, end_line, package, is_external FROM nodes WHERE kind IN ("
	args := make([]interface{}, len(kinds))
	for i, k := range kinds {
		if i > 0 {
			query += ", "
		}
		query += "?"
		args[i] = k
	}
	query += ")"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query nodes by kinds: %w", err)
	}
	defer rows.Close()

	var nodes []*Node
	for rows.Next() {
		n := &Node{}
		if err := rows.Scan(&n.ID, &n.Name, &n.Kind, &n.FilePath, &n.StartLine, &n.EndLine, &n.Package, &n.IsExternal); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}

	return nodes, nil
}

// FindEdgesBySource returns all edges originating from the given source node.
func (s *Store) FindEdgesBySource(sourceID int64) ([]*Edge, error) {
	rows, err := s.db.Query(
		"SELECT id, source_id, target_id, kind, file_path, line_number FROM edges WHERE source_id = ?",
		sourceID,
	)
	if err != nil {
		return nil, fmt.Errorf("query edges: %w", err)
	}
	defer rows.Close()

	var edges []*Edge
	for rows.Next() {
		e := &Edge{}
		if err := rows.Scan(&e.ID, &e.SourceID, &e.TargetID, &e.Kind, &e.FilePath, &e.LineNumber); err != nil {
			return nil, fmt.Errorf("scan edge: %w", err)
		}
		edges = append(edges, e)
	}

	return edges, nil
}

// FindEdgesByTarget returns all edges pointing to the given target node.
func (s *Store) FindEdgesByTarget(targetID int64) ([]*Edge, error) {
	rows, err := s.db.Query(
		"SELECT id, source_id, target_id, kind, file_path, line_number FROM edges WHERE target_id = ?",
		targetID,
	)
	if err != nil {
		return nil, fmt.Errorf("query edges: %w", err)
	}
	defer rows.Close()

	var edges []*Edge
	for rows.Next() {
		e := &Edge{}
		if err := rows.Scan(&e.ID, &e.SourceID, &e.TargetID, &e.Kind, &e.FilePath, &e.LineNumber); err != nil {
			return nil, fmt.Errorf("scan edge: %w", err)
		}
		edges = append(edges, e)
	}

	return edges, nil
}

// FindEdgesByKind returns all edges of the given kind.
func (s *Store) FindEdgesByKind(kind EdgeKind) ([]*Edge, error) {
	rows, err := s.db.Query(
		"SELECT id, source_id, target_id, kind, file_path, line_number FROM edges WHERE kind = ?",
		kind,
	)
	if err != nil {
		return nil, fmt.Errorf("query edges: %w", err)
	}
	defer rows.Close()

	var edges []*Edge
	for rows.Next() {
		e := &Edge{}
		if err := rows.Scan(&e.ID, &e.SourceID, &e.TargetID, &e.Kind, &e.FilePath, &e.LineNumber); err != nil {
			return nil, fmt.Errorf("scan edge: %w", err)
		}
		edges = append(edges, e)
	}

	return edges, nil
}

// FindAllEdges returns all edges in the store.
func (s *Store) FindAllEdges() ([]*Edge, error) {
	rows, err := s.db.Query(
		"SELECT id, source_id, target_id, kind, file_path, line_number FROM edges",
	)
	if err != nil {
		return nil, fmt.Errorf("query all edges: %w", err)
	}
	defer rows.Close()

	var edges []*Edge
	for rows.Next() {
		e := &Edge{}
		if err := rows.Scan(&e.ID, &e.SourceID, &e.TargetID, &e.Kind, &e.FilePath, &e.LineNumber); err != nil {
			return nil, fmt.Errorf("scan edge: %w", err)
		}
		edges = append(edges, e)
	}

	return edges, nil
}

// GetStats returns aggregate counts of nodes, edges, and packages.
func (s *Store) GetStats() (*Stats, error) {
	stats := &Stats{}

	err := s.db.QueryRow("SELECT COUNT(*) FROM nodes").Scan(&stats.NodeCount)
	if err != nil {
		return nil, fmt.Errorf("count nodes: %w", err)
	}

	err = s.db.QueryRow("SELECT COUNT(*) FROM edges").Scan(&stats.EdgeCount)
	if err != nil {
		return nil, fmt.Errorf("count edges: %w", err)
	}

	err = s.db.QueryRow("SELECT COUNT(*) FROM packages").Scan(&stats.PackageCount)
	if err != nil {
		return nil, fmt.Errorf("count packages: %w", err)
	}

	return stats, nil
}

// Stats holds aggregate counts for the graph.
type Stats struct {
	NodeCount    int
	EdgeCount    int
	PackageCount int
}

// Clear removes all nodes, edges, and packages from the store.
func (s *Store) Clear() error {
	_, err := s.db.Exec("DELETE FROM edges")
	if err != nil {
		return fmt.Errorf("clear edges: %w", err)
	}

	_, err = s.db.Exec("DELETE FROM nodes")
	if err != nil {
		return fmt.Errorf("clear nodes: %w", err)
	}

	_, err = s.db.Exec("DELETE FROM packages")
	if err != nil {
		return fmt.Errorf("clear packages: %w", err)
	}

	return nil
}

// DeleteNodesByFilePath removes all nodes whose file_path matches the given value.
func (s *Store) DeleteNodesByFilePath(filePath string) error {
	_, err := s.db.Exec("DELETE FROM edges WHERE source_id IN (SELECT id FROM nodes WHERE file_path = ?) OR target_id IN (SELECT id FROM nodes WHERE file_path = ?)", filePath, filePath)
	if err != nil {
		return fmt.Errorf("delete edges for file: %w", err)
	}

	_, err = s.db.Exec("DELETE FROM nodes WHERE file_path = ?", filePath)
	if err != nil {
		return fmt.Errorf("delete nodes for file: %w", err)
	}

	return nil
}

// DeleteEdgesByFilePath removes all edges whose file_path matches the given value.
func (s *Store) DeleteEdgesByFilePath(filePath string) error {
	_, err := s.db.Exec("DELETE FROM edges WHERE file_path = ?", filePath)
	if err != nil {
		return fmt.Errorf("delete edges for file: %w", err)
	}

	return nil
}
