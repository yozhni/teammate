package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/types"
)

// fakeLLM returns queued replies and records prompts.
type fakeLLM struct {
	replies     []string
	doneReasons []string
	errs        []error
	index       int
	prompts     [][]types.Message
	options     []*llm.ChatOptions
}

// Chat implements llm.LLMClient.
func (f *fakeLLM) Chat(_ context.Context, messages []types.Message, options *llm.ChatOptions) (*llm.ChatResponse, error) {
	f.prompts = append(f.prompts, messages)
	f.options = append(f.options, options)
	index := f.index
	if index < len(f.errs) && f.errs[index] != nil {
		f.index++
		return nil, f.errs[index]
	}
	reply := ""
	if index < len(f.replies) {
		reply = f.replies[index]
	}
	reason := ""
	if index < len(f.doneReasons) {
		reason = f.doneReasons[index]
	}
	f.index++
	return &llm.ChatResponse{
		Message:    types.Message{Role: "assistant", Content: reply},
		DoneReason: reason,
	}, nil
}

// ChatStream implements llm.LLMClient and is not used.
func (f *fakeLLM) ChatStream(context.Context, []types.Message, *llm.ChatOptions, func(llm.ChatResponse) bool) error {
	return nil
}

// Generate implements llm.LLMClient and is not used.
func (f *fakeLLM) Generate(context.Context, string, *llm.GenerateOptions) (*llm.GenerateResponse, error) {
	return nil, nil
}

// Embed implements llm.LLMClient and is not used.
func (f *fakeLLM) Embed(context.Context, []string) ([][]float32, error) { return nil, nil }

// TestDecodeModelJSON covers fenced, embedded and malformed replies.
func TestDecodeModelJSON(t *testing.T) {
	var target struct {
		Value string `json:"value"`
	}
	tests := []struct {
		reply   string
		want    string
		wantErr bool
	}{
		{`{"value":"a"}`, "a", false},
		{"```json\n{\"value\":\"b\"}\n```", "b", false},
		{`Here is the result: {"value":"c"} done`, "c", false},
		{"no object", "", true},
		{`{"value":"unterminated`, "", true},
		{`{"value":"d"` + "\n" + `}`, "d", false},
	}
	for _, tt := range tests {
		target.Value = ""
		err := decodeModelJSON(tt.reply, &target)
		if tt.wantErr {
			if err == nil {
				t.Fatalf("reply %q: expected an error", tt.reply)
			}
			continue
		}
		if err != nil {
			t.Fatalf("reply %q: %v", tt.reply, err)
		}
		if target.Value != tt.want {
			t.Fatalf("value = %q, want %q", target.Value, tt.want)
		}
	}
}

// TestLLMFeatureModel_Plan verifies budgets are applied and the plan parses.
func TestLLMFeatureModel_Plan(t *testing.T) {
	client := &fakeLLM{replies: []string{`{
		"summary":"add Sub",
		"files":["calc/sub.go"],
		"tests":[{"path":"calc/sub_test.go","name":"Sub","content":"package calc\n\nfunc TestSub(t *testing.T) {}\n"}],
		"risks":["none"]
	}`}}
	model, err := NewLLMFeatureModel(client, 5, 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := model.Plan(context.Background(), "add Sub", []string{"calc/calc.go"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.MaxFiles != 5 || plan.MaxSteps != 10 || plan.BudgetMinutes != 5 {
		t.Fatalf("budgets = %d/%d/%d", plan.MaxFiles, plan.MaxSteps, plan.BudgetMinutes)
	}
	if plan.Requirement != "add Sub" || len(plan.Tests) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if !strings.Contains(client.prompts[0][1].Content, "calc/calc.go") {
		t.Fatal("prompt omitted the file list")
	}
}

// TestLLMFeatureModel_Retry verifies one malformed reply is corrected.
func TestLLMFeatureModel_Retry(t *testing.T) {
	client := &fakeLLM{replies: []string{
		"not json",
		`{"kind":"test"}`,
	}}
	model, err := NewLLMFeatureModel(client, 5, 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	action, err := model.Next(context.Background(), FeatureState{MaxSteps: 10, Hashes: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if action.Kind != ActionTest {
		t.Fatalf("action = %+v", action)
	}
	if len(client.prompts) != 2 {
		t.Fatalf("attempts = %d, want 2", len(client.prompts))
	}
}

// TestLLMFeatureModel_NextActions verifies edit, patch, done and unknown kinds.
// TestLLMFeatureModel_RedactsSecrets verifies a key that reaches a prompt
// through file content, a refusal or a test output never leaves the process.
func TestLLMFeatureModel_RedactsSecrets(t *testing.T) {
	client := &fakeLLM{replies: []string{`{"kind":"done","claim":"ok"}`}}
	model, err := NewLLMFeatureModel(client, 5, 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	model.SetSecrets("sk-test-XYZ")
	state := FeatureState{
		Requirement: "rotate sk-test-XYZ",
		MaxSteps:    5,
		Reads: []FileRead{{
			Path:    "main.go",
			Content: "const key = \"sk-test-XYZ\"\n",
			Hash:    "abc",
		}},
	}
	if _, err := model.Next(context.Background(), state); err != nil {
		t.Fatal(err)
	}
	if len(client.prompts) != 1 {
		t.Fatalf("prompts = %d, want 1", len(client.prompts))
	}
	var user string
	for _, message := range client.prompts[0] {
		if message.Role == "user" {
			user += message.Content
		}
	}
	if strings.Contains(user, "sk-test-XYZ") {
		t.Fatalf("secret reached the prompt:\n%s", user)
	}
	if !strings.Contains(user, "[redacted]") {
		t.Fatalf("prompt has no redaction marker:\n%s", user)
	}
}

func TestLLMFeatureModel_NextActions(t *testing.T) {
	tests := []struct {
		name    string
		reply   string
		kind    string
		wantErr bool
	}{
		{"edit", `{"kind":"edit","path":"a.go","content":"package a\n","create":true}`, ActionEdit, false},
		{"patch", `{"kind":"patch","path":"a.go","patch":"@@ -1 +1 @@","expected_hash":"h"}`, ActionEdit, false},
		{"test", `{"kind":"test"}`, ActionTest, false},
		{"done", `{"kind":"done","claim":"ok"}`, ActionDone, false},
		{"unknown", `{"kind":"shell","command":"rm -rf /"}`, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, err := NewLLMFeatureModel(&fakeLLM{replies: []string{tt.reply, tt.reply}}, 5, 10, 5)
			if err != nil {
				t.Fatal(err)
			}
			action, err := model.Next(context.Background(), FeatureState{MaxSteps: 10, Hashes: map[string]string{}})
			if tt.wantErr {
				if err == nil {
					t.Fatalf("action = %+v, want an error", action)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if action.Kind != tt.kind {
				t.Fatalf("kind = %q, want %q", action.Kind, tt.kind)
			}
			if tt.name == "edit" && (action.Edit == nil || !action.Edit.Create) {
				t.Fatalf("edit = %+v", action.Edit)
			}
			if tt.name == "patch" && (action.Patch == nil || action.Patch.ExpectedHash != "h") {
				t.Fatalf("patch = %+v", action.Patch)
			}
		})
	}
}

// TestLLMFeatureModel_BoundsOutput verifies the reply-token cap is sent to the
// client. Without it a 3B model can generate until the request timeout.
func TestLLMFeatureModel_BoundsOutput(t *testing.T) {
	tests := []struct {
		name string
		set  int
		want int
	}{
		{"default", -1, defaultFeatureMaxOutputTokens},
		{"override", 123, 123},
		{"disabled", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeLLM{replies: []string{`{"kind":"done"}`}}
			model, err := NewLLMFeatureModel(client, 5, 10, 5)
			if err != nil {
				t.Fatal(err)
			}
			if tt.set >= 0 {
				model.SetMaxOutputTokens(tt.set)
			}
			if _, err := model.Next(context.Background(), FeatureState{}); err != nil {
				t.Fatal(err)
			}
			if len(client.options) != 1 || client.options[0] == nil {
				t.Fatalf("options = %+v", client.options)
			}
			if tt.want == 0 {
				if client.options[0].NumPredict != nil {
					t.Fatalf("NumPredict = %d, want no cap", *client.options[0].NumPredict)
				}
				return
			}
			if client.options[0].NumPredict == nil {
				t.Fatal("NumPredict is nil, want a cap")
			}
			if got := *client.options[0].NumPredict; got != tt.want {
				t.Fatalf("NumPredict = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestLLMFeatureModel_RetriesTruncatedReply verifies a token-cap truncation is
// fed back as a request for a smaller patch instead of being parsed as JSON.
func TestLLMFeatureModel_RetriesTruncatedReply(t *testing.T) {
	client := &fakeLLM{
		replies:     []string{`{"kind":"edit","content":"package calc`, `{"kind":"done"}`},
		doneReasons: []string{"length", "stop"},
	}
	model, err := NewLLMFeatureModel(client, 5, 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	action, err := model.Next(context.Background(), FeatureState{})
	if err != nil {
		t.Fatal(err)
	}
	if action.Kind != ActionDone {
		t.Fatalf("action = %+v", action)
	}
	if len(client.prompts) != 2 {
		t.Fatalf("prompts = %d, want 2", len(client.prompts))
	}
	last := client.prompts[1]
	if !strings.Contains(last[len(last)-1].Content, "truncated") {
		t.Fatalf("retry prompt = %q", last[len(last)-1].Content)
	}
}

// TestNextPrompt_EndsWithCompleteFileContract verifies the prompt ends with the
// output contract and names each file's first line. Measured on qwen2.5:3b:
// without it the model returned only the new function (39 bytes, no package
// clause); with it, 4/4 completions were the whole valid file.
func TestNextPrompt_EndsWithCompleteFileContract(t *testing.T) {
	state := FeatureState{
		Requirement: "Add Sub",
		Plan:        FeaturePlan{Summary: "add Sub", Files: []string{"calc/calc.go"}},
		MaxSteps:    12,
		Files:       []string{"calc/calc.go"},
		Hashes:      map[string]string{"calc/calc.go": "abc"},
		Reads: []FileRead{{
			Path:    "calc/calc.go",
			Hash:    "abc",
			Content: "\npackage calc\n\nfunc Add(a, b int) int { return a + b }\n",
		}},
		LastError: "edit did not change calc/calc.go",
	}
	prompt := nextPrompt(state)

	if !strings.Contains(prompt, "- calc/calc.go: package calc\n") {
		t.Fatalf("prompt does not name the file's first line:\n%s", prompt)
	}
	contract := strings.Index(prompt, "COMPLETE new contents")
	if contract < 0 {
		t.Fatalf("prompt has no complete-file contract:\n%s", prompt)
	}
	if contract < strings.Index(prompt, "edit did not change") {
		t.Fatalf("contract must come after the refusal:\n%s", prompt)
	}
	if last := strings.TrimSpace(strings.Split(strings.TrimSpace(prompt), "\n")[strings.Count(strings.TrimSpace(prompt), "\n")]); last != "- calc/calc.go: package calc" {
		t.Fatalf("last line = %q, want the file contract line", last)
	}
}

// TestLLMFeatureModel_PlanPromptForbidsTableShadowing verifies the plan prompt
// asks for direct assertions and forbids the table form that shadowed t in
// run 49517834670: the drafted test called t.Errorf on an int and the baseline
// failed to compile.
func TestLLMFeatureModel_PlanPromptForbidsTableShadowing(t *testing.T) {
	client := &fakeLLM{replies: []string{
		`{"summary":"s","files":["calc/calc.go"],"tests":[{"path":"calc/sub_test.go","name":"sub","content":"package calc\n\nfunc TestSub(t *testing.T) {}\n"}],"risks":[]}`,
	}}
	model, err := NewLLMFeatureModel(client, 4, 8, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Plan(context.Background(), "add Sub", []string{"calc/calc.go"}); err != nil {
		t.Fatal(err)
	}
	prompt := client.prompts[0][0].Content
	for _, want := range []string{"direct assertions", "never assign to t", "Do not use a table"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("plan prompt does not contain %q:\n%s", want, prompt)
		}
	}
}

// TestLLMFeatureModel_PlanPromptExampleIsValid verifies the example in the
// plan prompt itself satisfies every plan check. A 3B model follows a shape
// more closely than a rule list; the example must not teach a shape the
// validator rejects. Run 49522556200 showed the rules alone still produced
// malformed Go (missing ',' before newline in argument list).
func TestLLMFeatureModel_PlanPromptExampleIsValid(t *testing.T) {
	client := &fakeLLM{replies: []string{
		`{"summary":"s","files":["calc/calc.go"],"tests":[{"path":"calc/sub_test.go","name":"sub","content":"package calc\n\nfunc TestSub(t *testing.T) {}\n"}],"risks":[]}`,
	}}
	model, err := NewLLMFeatureModel(client, 4, 8, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Plan(context.Background(), "add Sub", []string{"calc/calc.go"}); err != nil {
		t.Fatal(err)
	}
	prompt := client.prompts[0][0].Content
	const marker = "Example shape (adapt names, package and paths to the requirement):\n"
	i := strings.Index(prompt, marker)
	if i < 0 {
		t.Fatal("plan prompt has no example shape")
	}
	line := prompt[i+len(marker):]
	if j := strings.IndexByte(line, '\n'); j >= 0 {
		line = line[:j]
	}
	var plan FeaturePlan
	if err := json.Unmarshal([]byte(line), &plan); err != nil {
		t.Fatalf("example is not JSON: %v\n%s", err, line)
	}
	plan.Requirement = "add Hello"
	plan.MaxFiles, plan.MaxSteps, plan.BudgetMinutes = 4, 8, 10
	if err := plan.Validate(); err != nil {
		t.Fatalf("example plan is invalid: %v", err)
	}
	if err := validateDraftedPlanBounds(plan); err != nil {
		t.Fatalf("example plan breaks the draft bounds: %v", err)
	}
}

// TestLLMFeatureModel_DoesNotRetryClientErrors verifies a timed-out or failed
// call is returned immediately. Retrying would queue another request behind the
// server task that is still running; measured once at 683s for 68 tokens.
func TestLLMFeatureModel_DoesNotRetryClientErrors(t *testing.T) {
	client := &fakeLLM{errs: []error{context.DeadlineExceeded, context.DeadlineExceeded}}
	model, err := NewLLMFeatureModel(client, 5, 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	_, err = model.Next(context.Background(), FeatureState{MaxSteps: 10, Hashes: map[string]string{}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want DeadlineExceeded", err)
	}
	if len(client.prompts) != 1 {
		t.Fatalf("client called %d times, want 1", len(client.prompts))
	}
}

// TestLLMFeatureModel_PlanRetriesInvalidTestContent verifies a plan whose Go
// test does not parse is sent back once with the reason. Writing such a test
// would turn the whole package red and no implementation edit could fix it.
func TestLLMFeatureModel_PlanRetriesInvalidTestContent(t *testing.T) {
	broken := `{"summary":"add Sub","files":["calc/calc.go"],"tests":[{"path":"calc/calc_test_model.go","name":"Sub","content":"\nfunc TestSub(t *testing.T) {}\n"}]}`
	good := `{"summary":"add Sub","files":["calc/calc.go"],"tests":[{"path":"calc/calc_test_model.go","name":"Sub","content":"package calc\n\nimport \"testing\"\n\nfunc TestSub(t *testing.T) {}\n"}]}`
	client := &fakeLLM{replies: []string{broken, good}}
	model, err := NewLLMFeatureModel(client, 5, 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := model.Plan(context.Background(), "add Sub", []string{"calc/calc.go"})
	if err != nil {
		t.Fatalf("plan = %v", err)
	}
	if len(plan.Tests) != 1 || !strings.HasPrefix(plan.Tests[0].Content, "package calc") {
		t.Fatalf("plan tests = %+v", plan.Tests)
	}
	if len(client.prompts) != 2 {
		t.Fatalf("client called %d times, want 2", len(client.prompts))
	}
	correction := client.prompts[1][1].Content
	if !strings.Contains(correction, "rejected") || !strings.Contains(correction, "does not parse") {
		t.Fatalf("correction prompt does not name the problem:\n%s", correction)
	}
}

// TestLLMFeatureModel_AsksForJSONFormat verifies every structured call is
// grammar-constrained. Unconstrained, a 3B model sometimes spends the whole
// reply-token cap on prose and is truncated ("reply was truncated by the token
// cap", run 49196469333); with format=json the same 600 tokens can only hold
// the object.
func TestLLMFeatureModel_AsksForJSONFormat(t *testing.T) {
	client := &fakeLLM{replies: []string{
		`{"summary":"s","files":["calc/calc.go"],"tests":[{"path":"calc/sub_test.go","name":"sub","content":"package calc\n\nfunc TestSub(t *testing.T) {}\n"}],"risks":[]}`,
		`{"kind":"done","claim":"ok"}`,
	}}
	model, err := NewLLMFeatureModel(client, 4, 8, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Plan(context.Background(), "add Sub", []string{"calc/calc.go"}); err != nil {
		t.Fatal(err)
	}
	if _, err := model.Next(context.Background(), FeatureState{}); err != nil {
		t.Fatal(err)
	}
	if len(client.options) != 2 {
		t.Fatalf("calls = %d, want 2", len(client.options))
	}
	for i, opts := range client.options {
		if opts == nil || opts.Format != "json" {
			t.Fatalf("call %d format = %+v, want \"json\"", i, opts)
		}
	}
}

// TestLLMFeatureModel_TruncationNamesTheTail verifies a truncated reply is
// reported with its length and last bytes. Run 49198789753 truncated twice at
// 600 tokens and the report only said "truncated by the token cap", which
// cannot distinguish prose from a repetition loop from an oversized object.
func TestLLMFeatureModel_TruncationNamesTheTail(t *testing.T) {
	client := &fakeLLM{
		replies:     []string{`{"kind":"edit","content":"` + strings.Repeat("x", 200) + `TAIL`, `{"kind":"done"}`},
		doneReasons: []string{"length", "stop"},
	}
	model, err := NewLLMFeatureModel(client, 5, 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Next(context.Background(), FeatureState{}); err != nil {
		t.Fatalf("second attempt should succeed: %v", err)
	}
	// The truncation is retried; force both attempts to truncate so the error
	// carries the diagnostic.
	client = &fakeLLM{
		replies:     []string{`{"kind":"edit","content":"abcTAIL`, `{"kind":"edit","content":"abcTAIL`},
		doneReasons: []string{"length", "length"},
	}
	model, err = NewLLMFeatureModel(client, 5, 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	_, err = model.Next(context.Background(), FeatureState{})
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "truncated by the token cap at") || !strings.Contains(msg, "abcTAIL") {
		t.Fatalf("error = %q, want length and tail", msg)
	}
}

// TestLLMFeatureModel_PlanCapFitsOneTest verifies the plan and next-action
// calls share the base cap. The plan was doubled to 1200 to fit extra test
// functions, but batch 49447670409 showed the cold plan still wrote 2957
// chars and the 1200-token call ran into the 5m model timeout. The cap now
// stays at 600 and validateDraftedPlanBounds keeps the plan to one test.
func TestLLMFeatureModel_PlanCapFitsOneTest(t *testing.T) {
	client := &fakeLLM{replies: []string{
		`{"summary":"s","files":["calc/calc.go"],"tests":[{"path":"calc/sub_test.go","name":"sub","content":"package calc\n\nfunc TestSub(t *testing.T) {}\n"}],"risks":[]}`,
		`{"kind":"done","claim":"ok"}`,
	}}
	model, err := NewLLMFeatureModel(client, 4, 8, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Plan(context.Background(), "add Sub", []string{"calc/calc.go"}); err != nil {
		t.Fatal(err)
	}
	if _, err := model.Next(context.Background(), FeatureState{}); err != nil {
		t.Fatal(err)
	}
	if len(client.options) != 2 {
		t.Fatalf("calls = %d, want 2", len(client.options))
	}
	for i, opts := range client.options {
		if opts.NumPredict == nil || *opts.NumPredict != defaultFeatureMaxOutputTokens {
			t.Fatalf("call %d cap = %v, want %d", i, opts.NumPredict, defaultFeatureMaxOutputTokens)
		}
	}
}

// TestLLMFeatureModel_TruncatedPlanAsksForSmallerPlan verifies a length stop
// on the plan retries at the same cap with a smaller-plan instruction. The old
// retry doubled 1200 -> 2400; run 1 of batch 49450795266 timed out at 5m
// before that retry could run.
func TestLLMFeatureModel_TruncatedPlanAsksForSmallerPlan(t *testing.T) {
	client := &fakeLLM{
		replies: []string{
			`{"summary":"s","files":["calc/calc.go"],"tests":[{"path":"calc/sub_test.go","name":"sub","content":"package calc\n\nfunc TestSub(t *testing.T) {}\n"`,
			`{"summary":"s","files":["calc/calc.go"],"tests":[{"path":"calc/sub_test.go","name":"sub","content":"package calc\n\nfunc TestSub(t *testing.T) {}\n"}],"risks":[]}`,
		},
		doneReasons: []string{"length", "stop"},
	}
	model, err := NewLLMFeatureModel(client, 4, 8, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Plan(context.Background(), "add Sub", []string{"calc/calc.go"}); err != nil {
		t.Fatal(err)
	}
	if len(client.options) != 2 {
		t.Fatalf("calls = %d, want 2", len(client.options))
	}
	for i, opts := range client.options {
		if opts.NumPredict == nil || *opts.NumPredict != defaultFeatureMaxOutputTokens {
			t.Fatalf("call %d cap = %v, want %d", i, opts.NumPredict, defaultFeatureMaxOutputTokens)
		}
	}
	last := client.prompts[1][len(client.prompts[1])-1].Content
	if !strings.Contains(last, "truncated") || !strings.Contains(last, "smaller plan") {
		t.Fatalf("retry prompt does not ask for a smaller plan: %q", last)
	}
	if strings.Contains(last, "smaller patch") {
		t.Fatalf("plan retry reused the next-action hint: %q", last)
	}
}

// TestLLMFeatureModel_PlanRepairsMissingPackage is the red-before for the
// repair: run 49519876005 failed both plan attempts with
// "expected 'package', found 'import'". Without repairMissingPackage, Plan
// rejects both replies and returns an error.
func TestLLMFeatureModel_PlanRepairsMissingPackage(t *testing.T) {
	reply := `{"summary":"s","files":["calc/calc.go"],"tests":[{"path":"calc/sub_test.go","name":"sub","content":"import \"testing\"\n\nfunc TestSub(t *testing.T) {}\n"}]}`
	client := &fakeLLM{replies: []string{reply, reply}}
	model, err := NewLLMFeatureModel(client, 4, 8, 10)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := model.Plan(context.Background(), "add Sub", []string{"calc/calc.go"})
	if err != nil {
		t.Fatalf("plan = %v", err)
	}
	if len(client.prompts) != 1 {
		t.Fatalf("client called %d times, want 1 (repaired in place)", len(client.prompts))
	}
	if got := plan.Tests[0].Content; !strings.HasPrefix(got, "package calc\n") {
		t.Fatalf("test content = %q, want a package calc clause", got)
	}
	if len(plan.Risks) == 0 || !strings.Contains(plan.Risks[0], "no package clause") {
		t.Fatalf("risks = %v, want the repair recorded", plan.Risks)
	}
}

// TestLLMFeatureModel_PlanRetriesMultipleTestFunctions is the red-before for
// the cold-plan bound: a plan with two Test functions is rejected and the
// model is asked for one. Before validateDraftedPlanBounds, the first reply
// was accepted and the run proceeded with the oversized test.
func TestLLMFeatureModel_PlanRetriesMultipleTestFunctions(t *testing.T) {
	oversized := `{"summary":"s","files":["calc/calc.go"],"tests":[{"path":"calc/sub_test.go","name":"sub","content":"package calc\n\nfunc TestSub(t *testing.T) {}\n\nfunc TestSubOverflow(t *testing.T) {}\n"}]}`
	single := `{"summary":"s","files":["calc/calc.go"],"tests":[{"path":"calc/sub_test.go","name":"sub","content":"package calc\n\nfunc TestSub(t *testing.T) {}\n"}]}`
	client := &fakeLLM{replies: []string{oversized, single}}
	model, err := NewLLMFeatureModel(client, 4, 8, 10)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := model.Plan(context.Background(), "add Sub", []string{"calc/calc.go"})
	if err != nil {
		t.Fatalf("plan = %v", err)
	}
	if len(plan.Tests) != 1 || strings.Count(plan.Tests[0].Content, "func Test") != 1 {
		t.Fatalf("plan tests = %+v", plan.Tests)
	}
	if len(client.prompts) != 2 {
		t.Fatalf("client called %d times, want 2", len(client.prompts))
	}
	correction := client.prompts[1][1].Content
	if !strings.Contains(correction, "exactly one test file") || !strings.Contains(correction, "2 test functions") {
		t.Fatalf("correction prompt does not name the bound:\n%s", correction)
	}
}
