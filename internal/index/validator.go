package index

import (
	"fmt"
	"os"
	"path/filepath"
)

type SQLiteValidator struct{}

func (v *SQLiteValidator) ValidateGraphDB(dir string) error {
	path := filepath.Join(dir, "graph.db")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open graph.db: %w", err)
	}
	defer f.Close()
	header := make([]byte, 16)
	n, _ := f.Read(header)
	if n < 16 || string(header[:16]) != "SQLite format 3\x00" {
		return fmt.Errorf("graph.db: not a valid SQLite file")
	}
	return nil
}
