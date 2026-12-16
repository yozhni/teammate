package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/types"
)

// maxModelParseAttempts is how many times one decision may be retried after a
// malformed reply. The second failure is reported; it is not looped forever.
const maxModelParseAttempts = 2

// maxPlanAttempts bounds how many times an invalid plan is sent back to the
// model with the validation error. Two attempts is one correction, not a loop.
const maxPlanAttempts = 2

// maxPromptOutput caps the test output copied into the next prompt.
const maxPromptOutput = 1500

// LLMFeatureModel asks one chat model for the plan and for each next action.
// The model never grades itself: the harness measures the tests.
type LLMFeatureModel struct {
	client          llm.LLMClient
	maxFiles        int
	maxSteps        int
	budgetMinutes   int
	maxOutputTokens int
	secrets         []string
}

// SetSecrets registers exact values that must never reach the provider. A key
// can appear in a project file, a test failure or a diff; every prompt is
// scrubbed before it is sent.
func (m *LLMFeatureModel) SetSecrets(secrets ...string) {
	m.secrets = m.secrets[:0]
	for _, secret := range secrets {
		if trimmed := strings.TrimSpace(secret); trimmed != "" {
			m.secrets = append(m.secrets, trimmed)
		}
	}
}

// redact replaces every registered secret in one string.
func (m *LLMFeatureModel) redact(text string) string {
	for _, secret := range m.secrets {
		text = strings.ReplaceAll(text, secret, "[redacted]")
	}
	return text
}

// redactMessages returns a copy of messages with registered secrets removed.
func (m *LLMFeatureModel) redactMessages(messages []types.Message) []types.Message {
	if len(m.secrets) == 0 {
		return messages
	}
	out := make([]types.Message, len(messages))
	for i, message := range messages {
		message.Content = m.redact(message.Content)
		out[i] = message
	}
	return out
}

// defaultFeatureMaxOutputTokens bounds one model reply when the caller does
// not set a cap. A 3B model asked for a whole file can otherwise generate
// until the client timeout; 600 tokens is the same bound the chat agent uses.
const defaultFeatureMaxOutputTokens = 600

// planOutputTokens returns the reply-token cap for the plan call, or 0 when
// the caller disabled the cap. The plan uses the base cap: doubling it to 1200
// did not stop the cold truncation (batch 49447670409 still wrote 2957 chars)
// and made the call slower than the 5m model timeout. The bound that works is
// one short test function in the prompt and validateDraftedPlanBounds, not a
// larger reply cap.
func (m *LLMFeatureModel) planOutputTokens() int {
	if m.maxOutputTokens <= 0 {
		return 0
	}
	return m.maxOutputTokens
}

// NewLLMFeatureModel creates the single-model adapter. The budgets are copied
// into every plan so the plan review shows the same limits the harness uses.
func NewLLMFeatureModel(client llm.LLMClient, maxFiles, maxSteps, budgetMinutes int) (*LLMFeatureModel, error) {
	if client == nil {
		return nil, fmt.Errorf("feature model client is nil")
	}
	if maxFiles <= 0 || maxSteps <= 0 || budgetMinutes <= 0 {
		return nil, fmt.Errorf("feature budgets must be positive")
	}
	return &LLMFeatureModel{
		client:          client,
		maxFiles:        maxFiles,
		maxSteps:        maxSteps,
		budgetMinutes:   budgetMinutes,
		maxOutputTokens: defaultFeatureMaxOutputTokens,
	}, nil
}

// SetMaxOutputTokens overrides the reply-token cap; 0 disables the cap.
func (m *LLMFeatureModel) SetMaxOutputTokens(n int) {
	if n < 0 {
		n = 0
	}
	m.maxOutputTokens = n
}

// Plan implements FeatureModel.
func (m *LLMFeatureModel) Plan(ctx context.Context, requirement string, files []string) (FeaturePlan, error) {
	system := `You are a software engineer planning a small, testable change.
Return exactly one JSON object and no prose. Schema:
{"summary":"string","files":["relative/path"],"interfaces":["string"],"tests":[{"path":"relative/path_test.ext","name":"behaviour","content":"complete file content"}],"risks":["string"]}
Example shape (adapt names, package and paths to the requirement):
{"summary":"add Hello","files":["greet/greet.go"],"interfaces":["func Hello(name string) string"],"tests":[{"path":"greet/greet_test.go","name":"TestHello","content":"package greet\n\nimport \"testing\"\n\nfunc TestHello(t *testing.T) {\n\tif got := Hello(\"world\"); got != \"hello world\" {\n\t\tt.Fatalf(\"Hello(world) = %q, want %q\", got, \"hello world\")\n\t}\n}"}],"risks":[]}
Rules:
- Write exactly one visible test file with exactly one func Test... function.
  Its content must be a complete, runnable test that fails before the change
  and passes after it. Use direct assertions on the testing.T parameter.
  Do not use a table, subtests or helper functions, and never assign to t.
  Keep the file short (at most 40 lines).
- Every test path must be a NEW file. Never reuse or overwrite a path from the
  repository listing; the existing tests are the project's oracle.
- Test and implementation paths are relative to the repository root.
- Do not invent existing files. Keep the change small.
- No hidden tests, no installs, no shell commands.`
	user := fmt.Sprintf("Requirement: %s\n\nRepository files:\n%s\n\nBudgets: %d files, %d steps, %d minutes.",
		requirement, strings.Join(files, "\n"), m.maxFiles, m.maxSteps, m.budgetMinutes)

	var lastErr error
	for attempt := 0; attempt < maxPlanAttempts; attempt++ {
		var plan FeaturePlan
		if err := m.askJSON(ctx, system, user, &plan, m.planOutputTokens(), modelRetry{
			hint: "Write a smaller plan: exactly one test file with exactly one short test function using direct assertions; do not use a table.",
		}); err != nil {
			return FeaturePlan{}, err
		}
		plan.Requirement = requirement
		plan.MaxFiles = m.maxFiles
		plan.MaxSteps = m.maxSteps
		plan.BudgetMinutes = m.budgetMinutes
		repairMissingPackage(&plan)
		if err := plan.Validate(); err != nil {
			lastErr = err
			user += planCorrection(err)
			continue
		}
		if err := validateDraftedPlanBounds(plan); err != nil {
			lastErr = err
			user += planCorrection(err)
			continue
		}
		return plan, nil
	}
	return FeaturePlan{}, fmt.Errorf("plan is still invalid after %d attempts: %w", maxPlanAttempts, lastErr)
}

// planCorrection renders the next plan prompt after a validation failure. The
// one-test rule is repeated because the cold model's measured failure mode is
// writing several test functions into one reply, which the token cap and the
// model timeout then truncate.
func planCorrection(err error) string {
	return "\n\nYour previous plan was rejected: " + err.Error() +
		"\nReturn a corrected plan that fixes exactly that problem. Every Go test file must start with a package clause. Write exactly one test file with exactly one short `func Test...` using direct assertions; do not use a table or assign to t."
}

// Next implements FeatureModel.
func (m *LLMFeatureModel) Next(ctx context.Context, state FeatureState) (FeatureAction, error) {
	system := `You are implementing a planned change. Return exactly one JSON object and no prose.
One of:
{"kind":"read","path":"relative/path"}
{"kind":"edit","path":"relative/path","content":"complete new file content","create":true}
{"kind":"edit","path":"relative/path","content":"complete new file content","expected_hash":"sha256 from the listing"}
{"kind":"patch","path":"relative/path","patch":"unified diff","expected_hash":"sha256 from the listing"}
{"kind":"test"}
{"kind":"done","claim":"what you believe is true"}
Rules:
- Read a file before editing it; the result includes its content and hash.
- Use create=true only for a new file.
- For an existing file, copy its expected_hash exactly; use patch for small changes.
- The harness runs the configured tests; do not claim success you did not measure.
- Keep within the remaining steps and the listed files.`
	user := nextPrompt(state)

	var raw struct {
		Kind         string `json:"kind"`
		Path         string `json:"path"`
		Content      string `json:"content"`
		Create       bool   `json:"create"`
		ExpectedHash string `json:"expected_hash"`
		Patch        string `json:"patch"`
		Claim        string `json:"claim"`
	}
	if err := m.askJSON(ctx, system, user, &raw, m.maxOutputTokens, modelRetry{
		doubleCap: true,
		hint:      "Use a smaller patch instead of repeating the whole file, and return one valid JSON object only.",
	}); err != nil {
		return FeatureAction{}, err
	}

	switch raw.Kind {
	case ActionRead:
		return FeatureAction{Kind: ActionRead, Path: raw.Path}, nil
	case ActionEdit:
		return FeatureAction{Kind: ActionEdit, Edit: &EditRequest{
			Path:         raw.Path,
			Content:      []byte(raw.Content),
			ExpectedHash: raw.ExpectedHash,
			Create:       raw.Create,
		}}, nil
	case "patch":
		return FeatureAction{Kind: ActionEdit, Patch: &PatchRequest{
			Path:         raw.Path,
			Patch:        raw.Patch,
			ExpectedHash: raw.ExpectedHash,
		}}, nil
	case ActionTest:
		return FeatureAction{Kind: ActionTest}, nil
	case ActionDone:
		return FeatureAction{Kind: ActionDone, Claim: raw.Claim}, nil
	default:
		return FeatureAction{}, fmt.Errorf("%w: %q", ErrInvalidAction, raw.Kind)
	}
}

// modelRetry describes how askJSON reacts to a reply truncated by the token
// cap. A plan retry asks for a smaller plan at the same cap; a next-action
// retry doubles the cap once because a whole-file edit can need more room.
type modelRetry struct {
	doubleCap bool
	hint      string
}

// askJSON calls the model and decodes one JSON object, retrying once with the
// parse error attached. numPredict is the reply-token cap for this call; 0
// means no cap. retry controls the length-stop retry.
func (m *LLMFeatureModel) askJSON(ctx context.Context, system, user string, target any, numPredict int, retry modelRetry) error {
	messages := []types.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}
	options := &llm.ChatOptions{Temperature: floatPtr(0), Format: "json"}
	if numPredict > 0 {
		options.NumPredict = intPtr(numPredict)
	}
	var lastErr error
	for attempt := 0; attempt < maxModelParseAttempts; attempt++ {
		messages = m.redactMessages(messages)
		resp, err := m.client.Chat(ctx, messages, options)
		if err != nil {
			return fmt.Errorf("llm call: %w", err)
		}
		reply := resp.Message.Content
		if resp.DoneReason == "length" {
			// The tail is the only way to see what filled the cap; without it
			// a truncation is indistinguishable from prose, a repetition loop
			// and an oversized object.
			lastErr = fmt.Errorf("reply was truncated by the token cap at %d chars, tail %q",
				len(reply), m.redact(tailOf(reply, 120)))
			// A plan retry at the same cap repeats the same prefix at
			// temperature 0, so the plan path asks for a smaller plan instead.
			// A next-action retry gets twice the room once, because a
			// whole-file edit can legitimately need it;
			// maxModelParseAttempts bounds the growth.
			if retry.doubleCap && numPredict > 0 {
				numPredict *= 2
				options = &llm.ChatOptions{Temperature: floatPtr(0), Format: "json", NumPredict: intPtr(numPredict)}
			}
			hint := retry.hint
			if hint == "" {
				hint = "Return one valid JSON object only."
			}
			messages = append(messages,
				types.Message{Role: "assistant", Content: reply},
				types.Message{Role: "user", Content: "Your reply was truncated. " + hint},
			)
			continue
		}
		if err := decodeModelJSON(reply, target); err != nil {
			lastErr = err
			messages = append(messages,
				types.Message{Role: "assistant", Content: reply},
				types.Message{Role: "user", Content: "Invalid reply: " + err.Error() + "\nReturn one valid JSON object only."},
			)
			continue
		}
		return nil
	}
	return fmt.Errorf("model reply is not valid JSON after %d attempts: %w", maxModelParseAttempts, lastErr)
}

// tailOf returns the last n bytes of s, at a rune boundary.
func tailOf(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := s[len(s)-n:]
	// Drop a leading partial rune: its first byte is a continuation byte.
	for len(cut) > 0 && (cut[0]&0xC0) == 0x80 {
		cut = cut[1:]
	}
	return cut
}

// decodeModelJSON accepts a bare object, a fenced block or an object embedded
// in prose, and decodes the first balanced object.
func decodeModelJSON(reply string, target any) error {
	trimmed := strings.TrimSpace(reply)
	if strings.HasPrefix(trimmed, "```") {
		if newline := strings.IndexByte(trimmed, '\n'); newline >= 0 {
			trimmed = trimmed[newline+1:]
		}
		trimmed = strings.TrimSuffix(strings.TrimSpace(trimmed), "```")
	}
	start := strings.IndexByte(trimmed, '{')
	if start < 0 {
		return fmt.Errorf("no JSON object found")
	}
	object, ok := jsonObject(trimmed[start:])
	if !ok {
		return fmt.Errorf("unbalanced or invalid JSON object")
	}
	if err := json.Unmarshal([]byte(object), target); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

// nextPrompt renders the measured state for the next decision.
func nextPrompt(state FeatureState) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Requirement: %s\n", state.Requirement)
	fmt.Fprintf(&sb, "Plan: %s\n", state.Plan.Summary)
	fmt.Fprintf(&sb, "Step %d of %d.\n", state.Step+1, state.MaxSteps)
	fmt.Fprintf(&sb, "Expected files: %s\n", strings.Join(state.Plan.Files, ", "))
	fmt.Fprintf(&sb, "Visible tests: %s\n", strings.Join(testPaths(state.Plan), ", "))

	paths := append([]string(nil), state.Files...)
	sort.Strings(paths)
	sb.WriteString("Files with current hashes:\n")
	for _, path := range paths {
		fmt.Fprintf(&sb, "- %s %s\n", path, state.Hashes[path])
	}
	if len(state.Edits) > 0 {
		sb.WriteString("Applied edits:\n")
		for _, edit := range state.Edits {
			fmt.Fprintf(&sb, "- %s (%d bytes)\n", edit.Path, edit.Bytes)
		}
	}
	renderReads(&sb, state.Reads)
	if state.LastError != "" {
		fmt.Fprintf(&sb, "Previous action was refused: %s\nCorrect it and continue.\n", state.LastError)
	}
	if state.LastTest != nil {
		fmt.Fprintf(&sb, "Last test: exit %d, timed out %v\n", state.LastTest.ExitCode, state.LastTest.TimedOut)
		output := state.LastTest.Output
		if len(output) > maxPromptOutput {
			output = output[len(output)-maxPromptOutput:]
		}
		fmt.Fprintf(&sb, "Last test output (tail):\n%s\n", output)
	}
	renderCompletionContract(&sb, state.Reads)
	return sb.String()
}

// renderCompletionContract ends the prompt with the output shape. A small
// model shown a file body continues it instead of replacing it: with the
// prompt ending at the content the model returns only the new function. The
// measured fix is to repeat, after the content and after any refusal, the
// first line the returned file must start with.
func renderCompletionContract(sb *strings.Builder, reads []FileRead) {
	sb.WriteString("Now return the JSON action. If you edit a file, \"content\" must be " +
		"the COMPLETE new contents of that file, keeping everything the task does " +
		"not change, and must start with the file's first line:\n")
	start := 0
	if len(reads) > maxPromptReads {
		start = len(reads) - maxPromptReads
	}
	seen := make(map[string]bool, len(reads)-start)
	for _, read := range reads[start:] {
		if seen[read.Path] {
			continue
		}
		seen[read.Path] = true
		if line := firstLine(read.Content); line != "" {
			fmt.Fprintf(sb, "- %s: %s\n", read.Path, line)
		}
	}
}

// firstLine returns the first non-blank line of content, trimmed.
func firstLine(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// maxPromptReads and maxPromptReadChars bound what file content is replayed
// into a prompt. The model can always read a file again.
const (
	maxPromptReads     = 8
	maxPromptReadChars = 12000
)

// renderReads writes the most recent reads, newest last, within the caps.
func renderReads(sb *strings.Builder, reads []FileRead) {
	if len(reads) == 0 {
		return
	}
	start := 0
	if len(reads) > maxPromptReads {
		start = len(reads) - maxPromptReads
	}
	sb.WriteString("Files read (content and hash):\n")
	used := 0
	for _, read := range reads[start:] {
		content := read.Content
		if used+len(content) > maxPromptReadChars {
			content = content[:max(0, maxPromptReadChars-used)]
		}
		used += len(content)
		fmt.Fprintf(sb, "--- %s (hash %s)\n%s\n", read.Path, read.Hash, content)
		if used >= maxPromptReadChars {
			sb.WriteString("(remaining file content omitted; read again if needed)\n")
			break
		}
	}
}

// floatPtr returns a pointer to value.
func floatPtr(value float64) *float64 { return &value }

// intPtr returns a pointer to value.
func intPtr(value int) *int { return &value }
