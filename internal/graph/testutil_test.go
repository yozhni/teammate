package graph

import (
	"path/filepath"
	"testing"
)

func createTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := CreateStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func assertNodeKind(t *testing.T, nodes []*Node, expected NodeKind) {
	t.Helper()
	if len(nodes) == 0 {
		t.Fatal("no nodes found")
	}
	for _, n := range nodes {
		if n.Kind != expected {
			t.Errorf("node %q: got kind %q, want %q", n.Name, n.Kind, expected)
		}
	}
}

func findNodeByName(nodes []*Node, name string) *Node {
	for _, n := range nodes {
		if n.Name == name {
			return n
		}
	}
	return nil
}
