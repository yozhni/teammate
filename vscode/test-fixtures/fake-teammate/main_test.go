package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newServer returns a fixture whose output is captured for assertions.
func newServer(root string) (*server, *bytes.Buffer) {
	out := &bytes.Buffer{}
	return &server{
		root:     root,
		stateDir: filepath.Join(root, ".teammate-test"),
		out:      out,
	}, out
}

// decodeResponses splits the captured output into JSON objects.
func decodeResponses(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var responses []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var response map[string]any
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			t.Fatalf("decode response %q: %v", line, err)
		}
		responses = append(responses, response)
	}
	return responses
}

func TestHandleInitialize(t *testing.T) {
	srv, out := newServer(t.TempDir())

	srv.handle(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)

	responses := decodeResponses(t, out)
	if len(responses) != 1 {
		t.Fatalf("got %d responses, want 1", len(responses))
	}
	if got := responses[0]["jsonrpc"]; got != "2.0" {
		t.Errorf("jsonrpc = %v, want 2.0", got)
	}
	if got := responses[0]["id"]; got != float64(1) {
		t.Errorf("id = %v, want 1", got)
	}
	result, ok := responses[0]["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is %T, want object", responses[0]["result"])
	}
	if got := result["protocolVersion"]; got != protocolVersion {
		t.Errorf("protocolVersion = %v, want %s", got, protocolVersion)
	}
	info, ok := result["serverInfo"].(map[string]any)
	if !ok {
		t.Fatalf("serverInfo is %T, want object", result["serverInfo"])
	}
	if got := info["name"]; got != "fake-teammate" {
		t.Errorf("serverInfo.name = %v, want fake-teammate", got)
	}
}

func TestHandleNotificationsAndMarker(t *testing.T) {
	root := t.TempDir()
	srv, out := newServer(root)

	srv.handle(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)

	if got := out.String(); got != "" {
		t.Errorf("notification wrote a response: %q", got)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".teammate-test", "fake-started.json"))
	if err != nil {
		t.Fatalf("read marker: %v", err)
	}
	var marker struct {
		PID         int    `json:"pid"`
		Root        string `json:"root"`
		Initialized bool   `json:"initialized"`
	}
	if err := json.Unmarshal(raw, &marker); err != nil {
		t.Fatalf("decode marker: %v", err)
	}
	if marker.PID != os.Getpid() {
		t.Errorf("marker pid = %d, want %d", marker.PID, os.Getpid())
	}
	if marker.Root != root {
		t.Errorf("marker root = %q, want %q", marker.Root, root)
	}
	if !marker.Initialized {
		t.Error("marker initialized = false, want true")
	}
}

func TestHandleToolsList(t *testing.T) {
	srv, out := newServer(t.TempDir())

	srv.handle(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)

	responses := decodeResponses(t, out)
	if len(responses) != 1 {
		t.Fatalf("got %d responses, want 1", len(responses))
	}
	result, ok := responses[0]["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is %T, want object", responses[0]["result"])
	}
	tools, ok := result["tools"].([]any)
	if !ok || len(tools) != 1 {
		t.Fatalf("tools = %v, want one tool", result["tools"])
	}
	tool, ok := tools[0].(map[string]any)
	if !ok {
		t.Fatalf("tool is %T, want object", tools[0])
	}
	if got := tool["name"]; got != "find_definition" {
		t.Errorf("tool name = %v, want find_definition", got)
	}
}

func TestHandleToolCalls(t *testing.T) {
	root := t.TempDir()
	tests := []struct {
		name string
		want string
	}{
		{name: "greet", want: filepath.Join(root, "sample.ts") + ":1-3"},
		{name: "missing", want: "No definitions found."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			srv, out := newServer(root)
			line := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"arguments":{"name":"` +
				test.name + `"}}}`
			srv.handle(line)

			responses := decodeResponses(t, out)
			if len(responses) != 1 {
				t.Fatalf("got %d responses, want 1", len(responses))
			}
			result, ok := responses[0]["result"].(map[string]any)
			if !ok {
				t.Fatalf("result is %T, want object", responses[0]["result"])
			}
			content, ok := result["content"].([]any)
			if !ok || len(content) != 1 {
				t.Fatalf("content = %v, want one block", result["content"])
			}
			block, ok := content[0].(map[string]any)
			if !ok {
				t.Fatalf("content block is %T, want object", content[0])
			}
			text, ok := block["text"].(string)
			if !ok {
				t.Fatalf("text is %T, want string", block["text"])
			}
			if !strings.Contains(text, test.want) {
				t.Errorf("text = %q, want it to contain %q", text, test.want)
			}
		})
	}
}

func TestHandleIgnoresInvalidInput(t *testing.T) {
	srv, out := newServer(t.TempDir())

	srv.handle("not json")
	srv.handle(`{"jsonrpc":"2.0","method":"unknown"}`)

	if got := out.String(); got != "" {
		t.Errorf("invalid or notification input wrote a response: %q", got)
	}
}

func TestRecordAppendsMethods(t *testing.T) {
	root := t.TempDir()
	srv, _ := newServer(root)

	srv.handle(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	srv.handle(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"arguments":{"name":"greet"}}}`)

	raw, err := os.ReadFile(filepath.Join(root, ".teammate-test", "fake.log"))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if got, want := string(raw), "initialize\ntools/call\n"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestWorkspaceRoot(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "serve and root", args: []string{"serve", "/repo"}, want: "/repo"},
		{name: "extra flags", args: []string{"--config", "c.yaml", "serve", "/repo"}, want: "/repo"},
		{name: "missing root", args: []string{"serve"}, want: "."},
		{name: "no serve", args: []string{"--help"}, want: "."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := workspaceRoot(test.args); got != test.want {
				t.Errorf("workspaceRoot(%v) = %q, want %q", test.args, got, test.want)
			}
		})
	}
}

func TestCommandArg(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		command string
		want    string
	}{
		{name: "status root", args: []string{"status", "/repo", "--json"}, command: "status", want: "/repo"},
		{name: "index with config first", args: []string{"--config", "c.yaml", "index", "/repo"}, command: "index", want: "/repo"},
		{name: "flag before root", args: []string{"status", "--json", "/repo"}, command: "status", want: "."},
		{name: "missing root", args: []string{"index"}, command: "index", want: "."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := commandArg(test.args, test.command); got != test.want {
				t.Errorf("commandArg(%v, %q) = %q, want %q", test.args, test.command, got, test.want)
			}
		})
	}
}

func TestPrintStatusJSONUsesPayloadFile(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, ".teammate-test")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := `{"config":{"path":"","model":"fake"},"index":{"exists":true,"index_path":"/w/.teammate/index","source_files":2,"stale":true}}`
	if err := os.WriteFile(filepath.Join(stateDir, "status.json"), []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}

	out := &bytes.Buffer{}
	if err := printStatusJSON(out, root); err != nil {
		t.Fatalf("printStatusJSON: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != payload {
		t.Errorf("output = %q, want the payload file", got)
	}
}

func TestPrintStatusJSONDefaultsToMissing(t *testing.T) {
	root := t.TempDir()

	out := &bytes.Buffer{}
	if err := printStatusJSON(out, root); err != nil {
		t.Fatalf("printStatusJSON: %v", err)
	}

	var payload struct {
		Index struct {
			Exists bool `json:"exists"`
			Stale  bool `json:"stale"`
		} `json:"index"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if payload.Index.Exists || payload.Index.Stale {
		t.Errorf("default payload = %+v, want a missing index", payload.Index)
	}
}

func TestFakeIndexWritesFreshStatus(t *testing.T) {
	root := t.TempDir()
	if err := fakeIndex(root); err != nil {
		t.Fatalf("fakeIndex: %v", err)
	}

	marker := filepath.Join(root, ".teammate-test", "indexed")
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("index marker: %v", err)
	}

	out := &bytes.Buffer{}
	if err := printStatusJSON(out, root); err != nil {
		t.Fatalf("printStatusJSON: %v", err)
	}
	var payload struct {
		Index struct {
			Exists bool `json:"exists"`
			Stale  bool `json:"stale"`
		} `json:"index"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if !payload.Index.Exists || payload.Index.Stale {
		t.Errorf("after index: %+v, want exists and not stale", payload.Index)
	}
}
