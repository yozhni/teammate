package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/agent"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/types"
)

// TestJSONStreamWritesEventsAndReport verifies the --json path emits one NDJSON
// object per event and a final report that carries the run error.
func TestJSONStreamWritesEventsAndReport(t *testing.T) {
	var buf bytes.Buffer
	stream := newNDJSONWriter(&buf)
	observe := jsonObserver(stream)
	observe(agent.FeatureEvent{Type: agent.EventPlan, Data: agent.FeaturePlan{Summary: "add Sub"}})
	emitReportEvent(stream, &agent.FeatureReport{Status: agent.StatusFailed}, errors.New("budget exceeded"))

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2:\n%s", len(lines), buf.String())
	}
	var first, last map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if first["type"] != agent.EventPlan {
		t.Fatalf("first event type = %v, want %s", first["type"], agent.EventPlan)
	}
	if err := json.Unmarshal([]byte(lines[1]), &last); err != nil {
		t.Fatal(err)
	}
	if last["type"] != "report" || last["error"] != "budget exceeded" {
		t.Fatalf("report = %v", last)
	}
	if _, ok := last["report"]; !ok {
		t.Fatal("report record has no report payload")
	}
}

// TestTextObserverShowsRefusalsAndStalls verifies text mode is not blind to a
// refused action or a slow model call, and stays quiet for a routine call.
func TestTextObserverShowsRefusalsAndStalls(t *testing.T) {
	var buf bytes.Buffer
	observe := textObserver(&buf)
	observe(agent.FeatureEvent{
		Type: agent.EventRefused,
		Data: "edit calc/x.go: file changed since it was read",
	})
	observe(agent.FeatureEvent{
		Type: agent.EventModel,
		Data: agent.ModelCall{Stage: "plan", Duration: 683 * time.Second},
	})
	observe(agent.FeatureEvent{
		Type: agent.EventModel,
		Data: agent.ModelCall{Stage: "next", Duration: 120 * time.Millisecond},
	})
	output := buf.String()
	if !strings.Contains(output, "Refused: edit calc/x.go") {
		t.Fatalf("refusal missing from output:\n%s", output)
	}
	if !strings.Contains(output, "plan took 11m23s") {
		t.Fatalf("stall missing from output:\n%s", output)
	}
	if strings.Contains(output, "120ms") {
		t.Fatalf("routine model call printed:\n%s", output)
	}
}

// TestEditsListAndRestore verifies the snapshot CLI reads and restores the
// worktree it is pointed at.
func TestEditsListAndRestore(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	if err := os.WriteFile(file, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := agent.NewSnapshotStore(root)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := store.Create([]agent.SnapshotInput{{
		Path: "a.txt", Content: []byte("old\n"), Mode: 0o644, Existed: true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	list := createEditsCmd()
	list.SetArgs([]string{"--worktree", root, "list"})
	var listed bytes.Buffer
	list.SetOut(&listed)
	if err := list.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed.String(), manifest.ID) || !strings.Contains(listed.String(), "a.txt") {
		t.Fatalf("list output = %q", listed.String())
	}

	restore := createEditsCmd()
	restore.SetArgs([]string{"--worktree", root, "restore", manifest.ID})
	var restored bytes.Buffer
	restore.SetOut(&restored)
	if err := restore.Execute(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "old\n" {
		t.Fatalf("content = %q, want old", content)
	}
}

// TestFeatureCLI_AskWithoutFlagRefuses verifies the default permission blocks
// before any worktree is created.
func TestFeatureCLI_AskWithoutFlagRefuses(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	cmd := createRootCmd()
	cmd.SetArgs([]string{"feature", "add a flag"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	err := cmd.Execute()
	if !errors.Is(err, agent.ErrEditsDenied) {
		t.Fatalf("error = %v, want ErrEditsDenied", err)
	}
}

// TestCLIApprover verifies --yes approves immediately and NDJSON without --yes
// uses the approval handshake instead of the terminal prompt.
func TestCLIApprover(t *testing.T) {
	approver, err := cliApprover(featureCLIOptions{yes: true}, nil, strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	approved, err := approver.Approve(t.Context(), agent.FeaturePlan{})
	if err != nil || !approved {
		t.Fatalf("approved = %v, %v", approved, err)
	}

	stream := newNDJSONWriter(&bytes.Buffer{})
	if _, err := cliApprover(featureCLIOptions{jsonOut: true}, stream, strings.NewReader("")); err != nil {
		t.Fatalf("NDJSON approval should be available: %v", err)
	}
}

// TestJSONApproverHandshake drives the documented approval exchange: one
// approval_request out, one matching approval in. The extension relies on the
// id echo so a stale line cannot approve a different plan.
func TestJSONApproverHandshake(t *testing.T) {
	for _, approve := range []bool{true, false} {
		t.Run(fmt.Sprintf("approve=%v", approve), func(t *testing.T) {
			outReader, outWriter := io.Pipe()
			inReader, inWriter := io.Pipe()
			approver := jsonApprover(newNDJSONWriter(outWriter), inReader)
			t.Cleanup(func() {
				if err := outReader.Close(); err != nil {
					t.Logf("close output pipe: %v", err)
				}
				if err := inWriter.Close(); err != nil {
					t.Logf("close input pipe: %v", err)
				}
			})

			type outcome struct {
				approved bool
				err      error
			}
			done := make(chan outcome, 1)
			go func() {
				approved, err := approver.Approve(t.Context(), agent.FeaturePlan{
					Requirement: "add Sub",
					Summary:     "add Sub",
					Tests:       []agent.TestSpec{{Path: "calc/sub_test.go", Name: "sub"}},
				})
				done <- outcome{approved: approved, err: err}
			}()

			line := bufio.NewReader(outReader)
			record, err := line.ReadString('\n')
			if err != nil {
				t.Fatalf("read approval request: %v", err)
			}
			var request approvalRequest
			if err := json.Unmarshal([]byte(record), &request); err != nil {
				t.Fatalf("decode request: %v", err)
			}
			if request.Type != approvalRequestType {
				t.Fatalf("type = %q", request.Type)
			}
			if request.ID == "" || !strings.Contains(request.Summary, "calc/sub_test.go") {
				t.Fatalf("request = %+v", request)
			}
			response, err := json.Marshal(approvalResponse{Type: approvalResponseType, ID: request.ID, Approve: approve})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := inWriter.Write(append(response, '\n')); err != nil {
				t.Fatalf("write response: %v", err)
			}

			select {
			case got := <-done:
				if got.err != nil || got.approved != approve {
					t.Fatalf("approved = %v, err = %v, want %v", got.approved, got.err, approve)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("approver did not return")
			}
		})
	}
}

// TestJSONApproverFailsClosed pins the three ways a client can fail to answer.
// None of them may approve: a crashed extension must not write code.
func TestJSONApproverFailsClosed(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"eof", "", "closed before a response"},
		{"not json", "approve\n", "not JSON"},
		{"mismatched id", `{"type":"approval","id":"other","approve":true}`, "does not match"},
		{"wrong type", `{"type":"plan","id":"other","approve":true}`, "does not match"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			approver := jsonApprover(newNDJSONWriter(&out), strings.NewReader(tt.input))
			approved, err := approver.Approve(t.Context(), agent.FeaturePlan{})
			if err == nil {
				t.Fatal("expected an error")
			}
			if approved {
				t.Fatal("a failed handshake must not approve")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want it to contain %q", err, tt.want)
			}
			if !strings.Contains(out.String(), approvalRequestType) {
				t.Fatalf("request was not written: %q", out.String())
			}
		})
	}
}

// cliSubTest is the visible acceptance test returned by the scripted model.
const cliSubTest = `package calc

import "testing"

func TestSub(t *testing.T) {
	if got := Sub(7, 2); got != 5 {
		t.Fatalf("Sub(7, 2) = %d, want 5", got)
	}
}
`

// cliSubImpl is the implementation the scripted model creates.
const cliSubImpl = "package calc\n\n// Sub returns a - b.\nfunc Sub(a, b int) int { return a - b }\n"

// scriptedFeatureClient is an LLMClient that returns one plan and one edit.
type scriptedFeatureClient struct {
	planReply string
	nextCalls int
}

// Chat returns the scripted plan or edit action based on the system prompt.
func (c *scriptedFeatureClient) Chat(_ context.Context, messages []types.Message, _ *llm.ChatOptions) (*llm.ChatResponse, error) {
	if len(messages) == 0 {
		return nil, fmt.Errorf("chat called with no messages")
	}
	if strings.Contains(messages[0].Content, "planning a small") {
		return &llm.ChatResponse{Message: types.Message{Role: "assistant", Content: c.planReply}}, nil
	}
	c.nextCalls++
	action := map[string]any{
		"kind":    "edit",
		"path":    "calc/sub.go",
		"content": cliSubImpl,
		"create":  true,
	}
	if c.nextCalls > 1 {
		action = map[string]any{"kind": "done", "claim": "sub added"}
	}
	data, err := json.Marshal(action)
	if err != nil {
		return nil, err
	}
	return &llm.ChatResponse{Message: types.Message{Role: "assistant", Content: string(data)}}, nil
}

// ChatStream is not used by the feature model.
func (c *scriptedFeatureClient) ChatStream(context.Context, []types.Message, *llm.ChatOptions, func(llm.ChatResponse) bool) error {
	return fmt.Errorf("chat stream is not scripted")
}

// Generate is not used by the feature model.
func (c *scriptedFeatureClient) Generate(context.Context, string, *llm.GenerateOptions) (*llm.GenerateResponse, error) {
	return nil, fmt.Errorf("generate is not scripted")
}

// Embed is not used by the feature model.
func (c *scriptedFeatureClient) Embed(context.Context, []string) ([][]float32, error) {
	return nil, fmt.Errorf("embed is not scripted")
}

// featureCLIRepo creates a small Go repository on a clean branch.
func featureCLIRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git not installed: %v", err)
	}
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	runGit("init", "-q", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test User")
	files := map[string]string{
		"go.mod":            "module fixture\n\ngo 1.21\n",
		"calc/calc.go":      "package calc\n\n// Add returns a + b.\nfunc Add(a, b int) int { return a + b }\n",
		"calc/calc_test.go": "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n",
	}
	for rel, content := range files {
		full := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit("add", ".")
	runGit("commit", "-q", "-m", "fixture")
	return repo
}

// TestRunFeatureCmdWith_DeliversAndReports drives the whole command body with
// injected config, workdir and scripted model client, in text and NDJSON modes.
func TestRunFeatureCmdWith_DeliversAndReports(t *testing.T) {
	planReply, err := json.Marshal(map[string]any{
		"summary": "add Sub to calc",
		"files":   []string{"calc/sub.go"},
		"tests": []map[string]any{{
			"path":    "calc/sub_test.go",
			"name":    "Sub subtracts",
			"content": cliSubTest,
		}},
		"risks": []string{"none"},
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		jsonOut bool
	}{
		{"text", false},
		{"json", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := featureCLIRepo(t)
			cfg := &config.Config{
				LLM: config.LLMConfig{ChatModel: "scripted", MaxOutputTokens: 600},
				Agent: config.AgentConfig{
					Edits:         config.EditsAllow,
					TestCommand:   "go test ./...",
					TestTimeout:   "2m",
					Plan:          config.PlanAuto,
					Sandbox:       config.SandboxNone,
					Git:           config.GitConfig{Commit: config.GitOnGreen, Push: config.GitOff, Remote: "origin"},
					MaxFiles:      5,
					MaxSteps:      10,
					BudgetMinutes: 5,
				},
			}
			deps := featureDependencies{
				getwd:      func() (string, error) { return repo, nil },
				loadConfig: func() (*config.Config, error) { return cfg, nil },
				newChatClient: func(*config.Config, int) (llm.LLMClient, error) {
					return &scriptedFeatureClient{planReply: string(planReply)}, nil
				},
			}

			var out, errOut bytes.Buffer
			cmd := &cobra.Command{}
			cmd.SetContext(t.Context())
			cmd.SetOut(&out)
			cmd.SetErr(&errOut)
			opts := featureCLIOptions{
				requirement: "add a Sub function to calc",
				slug:        "add-sub",
				baseDir:     t.TempDir(),
				allowEdits:  true,
				jsonOut:     tt.jsonOut,
			}
			if err := runFeatureCmdWith(cmd, opts, deps); err != nil {
				t.Fatalf("runFeatureCmdWith: %v\nout:\n%s\nerr:\n%s", err, out.String(), errOut.String())
			}

			if !tt.jsonOut {
				if !strings.Contains(out.String(), "Status: green") {
					t.Fatalf("text output missing green report:\n%s", out.String())
				}
				if !strings.Contains(errOut.String(), "Plan: add Sub to calc") || !strings.Contains(errOut.String(), "Edit: calc/sub.go") {
					t.Fatalf("progress output missing plan/edit:\n%s", errOut.String())
				}
				return
			}

			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			if len(lines) < 2 {
				t.Fatalf("NDJSON lines = %d, output:\n%s", len(lines), out.String())
			}
			var last struct {
				Type   string               `json:"type"`
				Report *agent.FeatureReport `json:"report"`
			}
			if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
				t.Fatalf("decode report line: %v\n%s", err, lines[len(lines)-1])
			}
			if last.Type != "report" || last.Report == nil || last.Report.Status != agent.StatusGreen {
				t.Fatalf("final record = %+v", last)
			}
			if last.Report.Commit == nil {
				t.Fatal("green run report has no commit")
			}
			content, err := os.ReadFile(filepath.Join(last.Report.Worktree, "calc", "sub.go"))
			if err != nil {
				t.Fatal(err)
			}
			if string(content) != cliSubImpl {
				t.Fatalf("worktree content = %q", content)
			}
		})
	}
}
