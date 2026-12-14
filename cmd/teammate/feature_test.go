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
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/agent"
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
