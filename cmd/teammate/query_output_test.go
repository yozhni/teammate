package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
)

func TestPrintQueryResult(t *testing.T) {
	const answer = "The Execute method is defined in command.go."

	tests := []struct {
		name     string
		useAgent bool
		response string
		want     string
	}{
		{"agent prints the answer", true, answer, answer + "\n"},
		{"streamed answer prints only a newline", false, answer, "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := printQueryResult(&buf, tt.useAgent, tt.response); err != nil {
				t.Fatal(err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}
			if tt.useAgent && !strings.Contains(buf.String(), answer) {
				t.Errorf("agent answer missing from output %q", buf.String())
			}
		})
	}
}

// stubGraphQuerier is a minimal graphQuerier for CLI formatting tests.
type stubGraphQuerier struct {
	targets []*graph.Node
	callers map[int64][]*graph.CallerResult
}

func (s *stubGraphQuerier) SearchNodes(string) ([]*graph.Node, error) { return s.targets, nil }
func (s *stubGraphQuerier) FindReferenceTargets(string) ([]*graph.Node, error) {
	return s.targets, nil
}
func (s *stubGraphQuerier) FindCallers(id int64) ([]*graph.CallerResult, error) {
	return s.callers[id], nil
}
func (s *stubGraphQuerier) FindCallees(int64) ([]*graph.CalleeResult, error) { return nil, nil }
func (s *stubGraphQuerier) FindImplementations(int64) ([]*graph.ImplementorResult, error) {
	return nil, nil
}

func captureStdout(t *testing.T, fn func() error) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })

	if err := fn(); err != nil {
		if cerr := w.Close(); cerr != nil {
			t.Logf("close pipe: %v", cerr)
		}
		os.Stdout = old
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = old

	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestQueryGraphCallersFollowsQualifiedCallSite(t *testing.T) {
	node := &graph.Node{ID: 1, Name: "execute", Kind: graph.NodeFunction, FilePath: "command.go", StartLine: 905}
	gq := &stubGraphQuerier{
		targets: []*graph.Node{node},
		callers: map[int64][]*graph.CallerResult{
			1: {{Caller: &graph.Node{Name: "ExecuteC"}, CallSite: "command.go:1148"}},
		},
	}

	out := captureStdout(t, func() error {
		return queryGraph(gq, "execute", true, false, false)
	})
	if !strings.Contains(out, "ExecuteC at command.go:1148") {
		t.Errorf("caller output missing ExecuteC: %q", out)
	}
	if strings.Contains(out, "target ") {
		t.Errorf("caller output leaks a numeric target id: %q", out)
	}
}
