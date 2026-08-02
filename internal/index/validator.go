package index

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// SQLiteValidator checks that SQLite files have a valid header.
type SQLiteValidator struct{}

// ValidateGraphDB verifies that graph.db in the given directory is a valid SQLite file.
func (v *SQLiteValidator) ValidateGraphDB(dir string) (retErr error) {
	path := filepath.Join(dir, "graph.db")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open graph.db: %w", err)
	}
	defer func() {
		retErr = errors.Join(retErr, f.Close())
	}()
	header := make([]byte, 16)
	n, err := f.Read(header)
	if err != nil && err != io.EOF {
		return fmt.Errorf("read graph.db: %w", err)
	}
	if n < 16 || string(header[:16]) != "SQLite format 3\x00" {
		return fmt.Errorf("graph.db: not a valid SQLite file")
	}
	return nil
}
