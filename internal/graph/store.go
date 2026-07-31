package graph

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/glebarez/go-sqlite"
)

type NodeKind string

const (
	NodeFunction NodeKind = "function"
	NodeType     NodeKind = "type"
	NodePackage  NodeKind = "package"
	NodeImport   NodeKind = "import"
)

type EdgeKind string

const (
	EdgeCalls      EdgeKind = "calls"
	EdgeImports    EdgeKind = "imports"
	EdgeImplements EdgeKind = "implements"
	EdgeUses       EdgeKind = "uses"
)

type Node struct {
	ID        int64
	Name      string
	Kind      NodeKind
	FilePath  string
	StartLine int
	EndLine   int
	Package   string
	IsExternal bool
}

type Edge struct {
	ID         int64
	SourceID   int64
	TargetID   int64
	Kind       EdgeKind
	FilePath   string
	LineNumber int
}

type Package struct {
	ID         int64
	Name       string
	Version    string
	IsExternal bool
}

type Store struct {
	db *sql.DB
}

func CreateStore(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")

	store := &Store{db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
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

func (s *Store) Close() error {
	return s.db.Close()
}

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

type Stats struct {
	NodeCount    int
	EdgeCount    int
	PackageCount int
}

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

func (s *Store) GetLastUpdated() (time.Time, error) {
	var t time.Time
	err := s.db.QueryRow("SELECT MAX(created_at) FROM nodes").Scan(&t)
	if err == sql.ErrNoRows {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("get last updated: %w", err)
	}
	return t, nil
}
