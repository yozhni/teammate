package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/types"
)

// testBudget is an explicit context budget used by agent tests so trimming
// behavior is deterministic regardless of the machine's derived budget.
const testBudget = 8000

type mockLLMClient struct {
	responses []string
	calls     int
	seen      [][]types.Message
}

func (m *mockLLMClient) Chat(_ context.Context, msgs []types.Message, _ *llm.ChatOptions) (*llm.ChatResponse, error) {
	copied := append([]types.Message(nil), msgs...)
	m.seen = append(m.seen, copied)
	if m.calls >= len(m.responses) {
		return &llm.ChatResponse{Message: types.Message{Role: "assistant", Content: "<answer>done</answer>"}}, nil
	}
	resp := m.responses[m.calls]
	m.calls++
	return &llm.ChatResponse{Message: types.Message{Role: "assistant", Content: resp}}, nil
}

func (m *mockLLMClient) ChatStream(_ context.Context, _ []types.Message, _ *llm.ChatOptions, _ func(llm.ChatResponse) bool) error {
	return nil
}

func (m *mockLLMClient) Generate(_ context.Context, _ string, _ *llm.GenerateOptions) (*llm.GenerateResponse, error) {
	return &llm.GenerateResponse{}, nil
}

func (m *mockLLMClient) Embed(_ context.Context, _ []string) ([][]float32, error) {
	return nil, nil
}

func (m *mockLLMClient) Pull(_ context.Context, _ string) error { return nil }

func (m *mockLLMClient) List(_ context.Context) ([]llm.ModelInfo, error) {
	return nil, nil
}

func (m *mockLLMClient) Show(_ context.Context, _ string) (*llm.ModelInfo, error) {
	return nil, nil
}

func (m *mockLLMClient) Delete(_ context.Context, _ string) error { return nil }

type agentSearcher struct {
	results []index.Result
	query   *graph.Query
}

func (s *agentSearcher) Search(_ context.Context, _ string, _ int) ([]index.Result, error) {
	return s.results, nil
}

func (s *agentSearcher) GraphQuery() *graph.Query {
	return s.query
}

type mockTool struct {
	name   string
	result string
	err    error
}

func (t *mockTool) Name() string        { return t.name }
func (t *mockTool) Description() string { return "mock tool: " + t.name }
func (t *mockTool) Execute(_ context.Context, _ json.RawMessage) (string, error) {
	return t.result, t.err
}

func createTestSearcher(t *testing.T) index.Searcher {
	t.Helper()
	store, err := graph.CreateStore(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})
	return &agentSearcher{query: graph.CreateQuery(store)}
}

func TestAgent_SecondRequestCarriesHistory(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{
		responses: []string{"<answer>It belongs to package cobra.</answer>"},
	}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.SetHistory([]types.Message{
		{Role: "user", Content: "Which file defines Command?"},
		{Role: "assistant", Content: "command.go"},
	})

	if _, err := a.Run(context.Background(), "Which package does that file belong to?"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(client.seen) != 1 {
		t.Fatalf("expected one LLM request, got %d", len(client.seen))
	}
	got := client.seen[0]
	want := []types.Message{
		{Role: "system", Content: got[0].Content},
		{Role: "user", Content: "Which file defines Command?"},
		{Role: "assistant", Content: "command.go"},
		{Role: "user", Content: "Which package does that file belong to?"},
	}
	if len(got) != len(want) {
		t.Fatalf("request has %d messages, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Role != want[i].Role || got[i].Content != want[i].Content {
			t.Errorf("message %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if strings.Contains(got[3].Content, "<tool") {
		t.Error("the current query was replaced with a tool instruction")
	}
}

func TestAgent_EmptyHistoryNoOp(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{
		responses: []string{"<answer>done</answer>"},
	}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	if _, err := a.Run(context.Background(), "explain auth"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	got := client.seen[0]
	if len(got) != 2 {
		t.Fatalf("request has %d messages, want 2: %+v", len(got), got)
	}
	if got[0].Role != "system" || got[1].Role != "user" || got[1].Content != "explain auth" {
		t.Errorf("unexpected request shape: %+v", got)
	}
}

func TestAgent_SingleStep(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{
		responses: []string{"<answer>The auth module handles login.</answer>"},
	}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "found auth.go"}}

	answer, err := a.Run(context.Background(), "explain auth")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "The auth module handles login." {
		t.Errorf("expected 'The auth module handles login.', got %q", answer)
	}
}

func TestAgent_MultiStep(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{
		responses: []string{
			`<tool name="search" args>{"query": "auth"}</tool>`,
			"<answer>Auth handles user login.</answer>",
		},
	}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "found auth module"}}

	answer, err := a.Run(context.Background(), "explain auth")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "Auth handles user login." {
		t.Errorf("expected 'Auth handles user login.', got %q", answer)
	}
}

func TestAgent_MultipleToolCalls(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{
		responses: []string{
			`<tool name="search" args>{"query": "login"}</tool>`,
			`<tool name="read_file" args>{"path": "auth.go"}</tool>`,
			"<answer>Login authenticates users.</answer>",
		},
	}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{
		&mockTool{name: "search", result: "found login"},
		&mockTool{name: "read_file", result: "func Login() {}"},
	}

	answer, err := a.Run(context.Background(), "explain login")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "Login authenticates users." {
		t.Errorf("expected 'Login authenticates users.', got %q", answer)
	}
}

func TestAgent_MaxSteps(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{
		responses: []string{
			`<tool name="search" args>{"query": "a"}</tool>`,
			`<tool name="search" args>{"query": "b"}</tool>`,
			`<tool name="search" args>{"query": "c"}</tool>`,
		},
	}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.SetMaxSteps(3)
	a.tools = []Tool{&mockTool{name: "search", result: "result"}}

	_, err := a.Run(context.Background(), "test")
	if err == nil {
		t.Fatal("expected error for max steps")
	}
	if !strings.Contains(err.Error(), "max steps") {
		t.Errorf("expected 'max steps' in error, got %q", err.Error())
	}
}

func TestAgent_ToolError(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{
		responses: []string{
			`<tool name="search" args>{"query": "x"}</tool>`,
			"<answer>Recovered from error.</answer>",
		},
	}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", err: context.DeadlineExceeded}}

	answer, err := a.Run(context.Background(), "test")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "Recovered from error." {
		t.Errorf("expected 'Recovered from error.', got %q", answer)
	}
}

func TestParseToolCall(t *testing.T) {
	content := `I'll search for that.
<tool name="search" args>{"query": "auth"}</tool>
Let me check the results.`

	call, ok := parseToolCall(content)
	if !ok {
		t.Fatal("expected parse to succeed")
	}
	if call.Name != "search" {
		t.Errorf("expected name 'search', got %q", call.Name)
	}
	if !strings.Contains(call.Args, "auth") {
		t.Errorf("expected args to contain 'auth', got %q", call.Args)
	}
}

func TestParseToolCall_NoTool(t *testing.T) {
	_, ok := parseToolCall("just a regular response")
	if ok {
		t.Fatal("expected parse to fail")
	}
}

func TestExtractAnswer(t *testing.T) {
	answer := extractAnswer("Here is the answer: <answer>The auth module is well-tested.</answer>")
	if answer != "The auth module is well-tested." {
		t.Errorf("expected 'The auth module is well-tested.', got %q", answer)
	}
}

// TestExtractAnswer_MultipleBlocks covers the split reply from batch 2,
// def-legacy r2/r3: the model put the lead-in sentence in one block and the
// file path in the next, and the old first-block-only rule dropped the path.
func TestExtractAnswer_MultipleBlocks(t *testing.T) {
	content := "<answer>The definition is in the file:</answer>\n" +
		"<answer>args.go</answer>"
	want := "The definition is in the file: args.go"
	if got := extractAnswer(content); got != want {
		t.Errorf("extractAnswer = %q, want %q", got, want)
	}
}

func TestExtractAnswer_NoAnswer(t *testing.T) {
	answer := extractAnswer("no answer tags here")
	if answer != "" {
		t.Errorf("expected empty, got %q", answer)
	}
}

// The model sometimes uses <answer> as a label and puts the explanation after
// the closing tag. Candidate 5 probe volume run 4 replied
// "<answer>_extract_volume_spec</answer> is a function found in ..." and the
// old extractor returned only the symbol, dropping the volume explanation and
// failing the E2E expect_any matcher.
func TestExtractAnswer_TrailingProseAfterBlock(t *testing.T) {
	content := "<answer>_extract_volume_spec</answer> is a function found in the `core/database.py` file, designed to extract a measurable volume specification like '50 mL' from a query text. It uses a regular expression."
	got := extractAnswer(content)
	for _, want := range []string{"_extract_volume_spec", "measurable volume specification", "regular expression"} {
		if !strings.Contains(got, want) {
			t.Errorf("extractAnswer missing %q: %q", want, got)
		}
	}

	toolTail := `<answer>ok</answer><tool name="search" args>{"query": "x"}</tool>`
	if got := extractAnswer(toolTail); got != "ok" {
		t.Errorf("extractAnswer with trailing tool tag = %q, want ok", got)
	}
}

func TestValidateAgentPath_AbsolutePath(t *testing.T) {
	_, err := validateAgentPath("/etc/passwd")
	if err == nil {
		t.Fatal("expected error for absolute path")
	}
}

func TestValidateAgentPath_PathTraversal(t *testing.T) {
	_, err := validateAgentPath("../../etc/passwd")
	if err == nil {
		t.Fatal("expected error for path traversal")
	}
}

func TestValidateAgentPath_EmbeddedTraversal(t *testing.T) {
	_, err := validateAgentPath("src/../../etc/passwd")
	if err == nil {
		t.Fatal("expected error for embedded traversal")
	}
}

func TestValidateAgentPath_CleanPath(t *testing.T) {
	path, err := validateAgentPath("internal/main.go")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "internal/main.go" {
		t.Errorf("expected 'internal/main.go', got %q", path)
	}
}

func TestReadFileTool_PathTraversal(t *testing.T) {
	tool := &ReadFileTool{}
	args, err := json.Marshal(map[string]interface{}{
		"path": "../../etc/passwd",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = tool.Execute(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for path traversal")
	}
}

func TestReadFileTool_AbsolutePath(t *testing.T) {
	tool := &ReadFileTool{}
	args, err := json.Marshal(map[string]interface{}{
		"path": "/etc/passwd",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = tool.Execute(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for absolute path")
	}
}

func TestReadFileTool_ValidFile(t *testing.T) {
	// Write a file relative to the current working directory
	relPath := filepath.Join("testdata_agent_test", "test_read.go")
	if err := os.MkdirAll("testdata_agent_test", 0755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll("testdata_agent_test") })

	if err := os.WriteFile(relPath, []byte("package main\n\nfunc main() {}"), 0644); err != nil {
		t.Fatal(err)
	}

	tool := &ReadFileTool{}
	args, err := json.Marshal(map[string]interface{}{
		"path":       relPath,
		"start_line": 1,
		"end_line":   2,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := tool.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "package main") {
		t.Error("expected file content in result")
	}
}

func TestAgent_ContextBudget(t *testing.T) {
	for _, steps := range []int{1, 3, 10, 20} {
		t.Run(fmt.Sprintf("steps=%d", steps), func(t *testing.T) {
			searcher := createTestSearcher(t)
			responses := make([]string, steps)
			for i := range responses {
				responses[i] = `<tool name="search" args>{"query": "q"}</tool>`
			}
			client := &mockLLMClient{responses: responses}

			a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
			a.SetMaxSteps(steps)
			a.tools = []Tool{&mockTool{name: "search", result: strings.Repeat("x", 3000)}}

			// Large query + system prompt forces trimming once history grows.
			bigQuery := "query " + strings.Repeat("y", 1000)
			if _, err := a.Run(context.Background(), bigQuery); err == nil {
				t.Fatal("expected error for max steps without final answer")
			}

			for i, msgs := range client.seen {
				if got := index.EstimateTokens(joined(msgs)); got > testBudget {
					t.Errorf("step %d: estimated %d tokens exceeds budget %d", i, got, testBudget)
				}
				if msgs[0].Role != "system" {
					t.Errorf("step %d: system prompt dropped", i)
				}
			}
		})
	}
}

func TestTrimHistory_UnderBudget(t *testing.T) {
	msgs := []types.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "query"},
		{Role: "assistant", Content: "tool call"},
		{Role: "user", Content: "result"},
	}
	a := &Agent{contextBudget: testBudget}
	got := a.trimHistory(msgs)
	if len(got) != len(msgs) {
		t.Fatalf("expected unchanged length %d, got %d", len(msgs), len(got))
	}
}

func TestTrimHistory_ShortMessages(t *testing.T) {
	msgs := []types.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "query"},
	}
	a := &Agent{contextBudget: testBudget}
	got := a.trimHistory(msgs)
	if len(got) != 2 {
		t.Fatalf("expected length 2, got %d", len(got))
	}
}

func TestTrimHistory_OverBudgetDropsOldest(t *testing.T) {
	var msgs []types.Message
	msgs = append(msgs, types.Message{Role: "system", Content: "sys"})
	msgs = append(msgs, types.Message{Role: "user", Content: "query"})
	for i := 0; i < 5; i++ {
		msgs = append(msgs,
			types.Message{Role: "assistant", Content: fmt.Sprintf("call %d", i)},
			types.Message{Role: "user", Content: strings.Repeat("r", 5000)})
	}

	a := &Agent{contextBudget: testBudget}
	got := a.trimHistory(msgs)
	if got[0].Role != "system" {
		t.Fatalf("system prompt dropped from head")
	}
	if got[1].Role != "user" || got[1].Content != "query" {
		t.Fatalf("user query dropped from head")
	}
	if estimateMessageTokens(got) > testBudget {
		t.Fatalf("trimmed history still over budget: %d", estimateMessageTokens(got))
	}
	if len(got) < len(msgs) {
		t.Logf("dropped %d oldest message pairs", (len(msgs)-len(got))/2)
	}
}

func TestTrimHistory_KeepsNewestPairs(t *testing.T) {
	msgs := []types.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "query"},
	}
	for i := 0; i < 5; i++ {
		msgs = append(msgs,
			types.Message{Role: "assistant", Content: fmt.Sprintf("call %d", i)},
			types.Message{Role: "user", Content: strings.Repeat("r", 5000)})
	}

	a := &Agent{contextBudget: 2000}
	got := a.trimHistory(msgs)

	if got[0].Role != "system" || got[1].Content != "query" {
		t.Fatalf("fixed prefix changed: %+v", got[:2])
	}
	if !containsMessage(got, "call 4") {
		t.Error("newest step pair was dropped")
	}
	if containsMessage(got, "call 0") {
		t.Error("oldest step pair survived")
	}
}

func TestTrimHistory_HistoryAndQueryPreserved(t *testing.T) {
	history := []types.Message{
		{Role: "user", Content: "prior question"},
		{Role: "assistant", Content: "prior answer"},
	}
	msgs := []types.Message{
		{Role: "system", Content: "sys"},
		history[0],
		history[1],
		{Role: "user", Content: "current query"},
	}
	for i := 0; i < 5; i++ {
		msgs = append(msgs,
			types.Message{Role: "assistant", Content: fmt.Sprintf("call %d", i)},
			types.Message{Role: "user", Content: strings.Repeat("r", 5000)})
	}

	a := &Agent{contextBudget: 2500, history: history}
	got := a.trimHistory(msgs)

	if len(got) < 4 {
		t.Fatalf("fixed prefix was truncated: %+v", got)
	}
	if got[0].Role != "system" || got[0].Content != "sys" {
		t.Errorf("system prompt changed: %+v", got[0])
	}
	for i, want := range history {
		if got[1+i] != want {
			t.Errorf("history message %d = %+v, want %+v", i, got[1+i], want)
		}
	}
	if got[3].Role != "user" || got[3].Content != "current query" {
		t.Errorf("current query changed: %+v", got[3])
	}
	if containsMessage(got, "call 0") {
		t.Error("oldest step pair survived")
	}
	if !containsMessage(got, "call 4") {
		t.Error("newest step pair was dropped")
	}
}

func containsMessage(msgs []types.Message, content string) bool {
	for _, msg := range msgs {
		if msg.Content == content {
			return true
		}
	}
	return false
}

func TestReadFileTool_WindowCap(t *testing.T) {
	relPath := filepath.Join("testdata_agent_test", "window.go")
	if err := os.MkdirAll("testdata_agent_test", 0755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll("testdata_agent_test") })

	var sb strings.Builder
	for i := 0; i < 1000; i++ {
		sb.WriteString("line of code\n")
	}
	if err := os.WriteFile(relPath, []byte(sb.String()), 0644); err != nil {
		t.Fatal(err)
	}

	tool := &ReadFileTool{}
	args, err := json.Marshal(map[string]interface{}{
		"path":       relPath,
		"start_line": 1,
		"end_line":   1000,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := tool.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if lines := strings.Count(result, "\n"); lines > maxReadFileWindow+1 {
		t.Errorf("expected <= %d lines, got %d", maxReadFileWindow, lines)
	}
}

func TestSearchTool_TopKClamp(t *testing.T) {
	searcher := createTestSearcher(t)
	tool := &SearchTool{searcher: searcher}

	oversized := marshalRaw(t, map[string]interface{}{"query": "auth", "top_k": 100})
	if _, err := tool.Execute(context.Background(), oversized); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func marshalRaw(t *testing.T, v map[string]interface{}) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func joined(msgs []types.Message) string {
	var sb strings.Builder
	for _, m := range msgs {
		sb.WriteString(m.Content)
	}
	return sb.String()
}

func TestAgent_SetStackInSystemPrompt(t *testing.T) {
	a := CreateAgent(&mockLLMClient{}, createTestSearcher(t), 50*1024*1024, testBudget)
	a.SetStack("Languages: Go | Frameworks: gin")

	prompt := a.buildSystemPrompt()
	if !strings.Contains(prompt, "Languages: Go") {
		t.Errorf("system prompt missing stack summary:\n%s", prompt)
	}

	// Empty stack adds no section.
	b := CreateAgent(&mockLLMClient{}, createTestSearcher(t), 50*1024*1024, testBudget)
	if strings.Contains(b.buildSystemPrompt(), "Project stack:") {
		t.Error("system prompt should not include a stack section when unset")
	}
}
