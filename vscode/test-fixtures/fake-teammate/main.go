// Command fake-teammate is a minimal MCP stdio server for the VS Code host
// test. It answers initialize, tools/list and tools/call, writes a startup
// marker after the handshake, and exits when stdin closes.
//
// It is a Go program so the host test can spawn one native executable on
// macOS, Linux and Windows without a shebang, a shell or a chmod.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const protocolVersion = "2025-06-18"

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  struct {
		Arguments struct {
			Name string `json:"name"`
		} `json:"arguments"`
	} `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
}

// server holds the fixture state for one host test run.
type server struct {
	root     string
	stateDir string
	out      io.Writer
}

func main() {
	args := os.Args[1:]
	switch {
	case hasCommand(args, "serve"):
		root := workspaceRoot(args)
		srv := &server{
			root:     root,
			stateDir: filepath.Join(root, ".teammate-test"),
			out:      os.Stdout,
		}
		if err := srv.serve(os.Stdin); err != nil {
			fmt.Fprintf(os.Stderr, "fake-teammate: %v\n", err)
			os.Exit(1)
		}
	case hasCommand(args, "status"):
		if err := printStatusJSON(os.Stdout, commandArg(args, "status")); err != nil {
			fmt.Fprintf(os.Stderr, "fake-teammate: status: %v\n", err)
			os.Exit(1)
		}
	case hasCommand(args, "index"):
		if err := fakeIndex(commandArg(args, "index")); err != nil {
			fmt.Fprintf(os.Stderr, "fake-teammate: index: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "fake-teammate: unsupported command %v\n", args)
		os.Exit(2)
	}
}

// hasCommand reports whether args contain command as a bare word.
func hasCommand(args []string, command string) bool {
	for _, arg := range args {
		if arg == command {
			return true
		}
	}
	return false
}

// commandArg returns the first non-flag argument after command, or ".".
func commandArg(args []string, command string) string {
	for index, arg := range args {
		if arg != command || index+1 >= len(args) {
			continue
		}
		if !strings.HasPrefix(args[index+1], "-") {
			return args[index+1]
		}
	}
	return "."
}

// workspaceRoot returns the root argument that follows `serve`.
func workspaceRoot(args []string) string {
	return commandArg(args, "serve")
}

// printStatusJSON prints the fake index status, preferring a payload the host
// suite placed in .teammate-test/status.json over the default.
func printStatusJSON(out io.Writer, root string) error {
	path := filepath.Join(root, ".teammate-test", "status.json")
	data, err := os.ReadFile(path)
	if err == nil {
		if _, writeErr := out.Write(data); writeErr != nil {
			return fmt.Errorf("write status: %w", writeErr)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read status payload: %w", err)
	}
	return encodeJSON(out, defaultStatus(root, false))
}

// defaultStatus builds a status payload for root.
func defaultStatus(root string, exists bool) map[string]any {
	now := time.Now()
	indexedAt := now.Add(-time.Hour)
	if exists {
		indexedAt = now
	}
	return map[string]any{
		"config": map[string]any{"path": "", "model": "fake"},
		"index": map[string]any{
			"exists":        exists,
			"index_path":    filepath.Join(root, ".teammate", "index"),
			"indexed_at":    indexedAt.Format(time.RFC3339),
			"newest_source": now.Add(-2 * time.Hour).Format(time.RFC3339),
			"source_files":  1,
			"stale":         false,
		},
	}
}

// fakeIndex records that it ran and flips the status payload to fresh.
func fakeIndex(root string) error {
	stateDir := filepath.Join(root, ".teammate-test")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "indexed"), []byte("indexed\n"), 0o644); err != nil {
		return fmt.Errorf("write marker: %w", err)
	}
	file, err := os.Create(filepath.Join(stateDir, "status.json"))
	if err != nil {
		return fmt.Errorf("create status payload: %w", err)
	}
	if err := encodeJSON(file, defaultStatus(root, true)); err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}

// encodeJSON writes v as indented JSON.
func encodeJSON(w io.Writer, v any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(v); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	return nil
}

// serve reads newline-delimited JSON-RPC until stdin closes.
func (s *server) serve(in io.Reader) error {
	reader := bufio.NewReader(in)
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			s.handle(line)
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("read stdin: %w", err)
		}
	}
}

// handle answers one JSON-RPC message and records its method for the suite.
func (s *server) handle(line string) {
	var req request
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: ignoring non-JSON line: %v\n", err)
		return
	}
	s.record(req.Method)

	switch req.Method {
	case "initialize":
		s.send(req.ID, map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "fake-teammate", "version": "0.0.0"},
		})
	case "notifications/initialized":
		s.writeMarker()
	case "tools/list":
		s.send(req.ID, map[string]any{"tools": []any{findDefinitionTool()}})
	case "tools/call":
		s.send(req.ID, toolResult(s.root, req.Params.Arguments.Name))
	default:
		if len(req.ID) > 0 {
			s.send(req.ID, map[string]any{})
		}
	}
}

func findDefinitionTool() map[string]any {
	return map[string]any{
		"name":        "find_definition",
		"description": "Find where a function, type, or variable is defined",
		"inputSchema": map[string]any{
			"type":       "object",
			"properties": map[string]any{"name": map[string]any{"type": "string"}},
			"required":   []string{"name"},
		},
	}
}

// toolResult returns the graph definition for greet and a miss otherwise.
func toolResult(root, name string) map[string]any {
	text := "No definitions found."
	if name == "greet" {
		text = fmt.Sprintf(
			"Graph definitions:\n- %s [function] %s:1-3\n",
			name,
			filepath.Join(root, "sample.ts"),
		)
	}
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}
}

// send writes one response line; notifications without an id are ignored.
func (s *server) send(id json.RawMessage, result any) {
	if len(id) == 0 {
		return
	}
	payload, err := json.Marshal(response{JSONRPC: "2.0", ID: id, Result: result})
	if err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: encode response: %v\n", err)
		return
	}
	payload = append(payload, '\n')
	if _, err := s.out.Write(payload); err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: write response: %v\n", err)
	}
}

// record appends the method to the suite's call log.
func (s *server) record(method string) {
	if err := os.MkdirAll(s.stateDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: create state dir: %v\n", err)
		return
	}
	file, err := os.OpenFile(
		filepath.Join(s.stateDir, "fake.log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY,
		0o644,
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: open log: %v\n", err)
		return
	}
	if _, err := file.WriteString(method + "\n"); err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: write log: %v\n", err)
	}
	if err := file.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: close log: %v\n", err)
	}
}

// writeMarker records the pid and root after the handshake.
func (s *server) writeMarker() {
	if err := os.MkdirAll(s.stateDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: create state dir: %v\n", err)
		return
	}
	var payload bytes.Buffer
	encoder := json.NewEncoder(&payload)
	if err := encoder.Encode(map[string]any{
		"pid":         os.Getpid(),
		"root":        s.root,
		"initialized": true,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: encode marker: %v\n", err)
		return
	}
	path := filepath.Join(s.stateDir, "fake-started.json")
	if err := os.WriteFile(path, payload.Bytes(), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "fake-teammate: write marker: %v\n", err)
	}
}
