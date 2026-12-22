// Package agent provides a multi-step reasoning agent that chains LLM calls with tool execution.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/types"
)

const defaultMaxSteps = 10

// maxMalformedCalls is how many unparseable tool calls in a row are sent back
// to the model for correction. The next one fails the run: a reply that
// reaches this bound must not be returned as the answer, because that is the
// raw-call leak C12 removes.
const maxMalformedCalls = 2

// maxUnstructuredRetries is how many opening replies with neither a tool call
// nor an <answer> block are sent back for a structured reply before the prose
// is accepted as-is. A plan-only reply ("I will first find its definition")
// is valid prose to the loop but no work to the tools; one reminder turns it
// into the intended tool call. Replies after a tool result are not retried,
// because measured call-less endings there were mostly correct answers.
const maxUnstructuredRetries = 1

// unstructuredReplyReminder tells the model why its call-less reply was not
// treated as a final answer and shows both structured reply forms.
const unstructuredReplyReminder = `Your reply contained neither a tool call nor an <answer> block. Reply with exactly one of:

1. The tool call you intended, with a complete tag and valid JSON arguments:
<tool name="search" args>{"query": "..."}</tool>
2. The final answer:
<answer>your answer here</answer>

Do not reply with only a description of what you intend to do.`

// maxFailedReads is how many read_file calls may fail in a row before the run
// stops. The C12 batch shows both sides of the bound: c12b/q4-r1 invented five
// paths and burned all ten steps, while c12b/q9-r1 failed the same path twice
// and then answered correctly. The stop is therefore at three failures, with
// the near-match suggestions carried in each tool error.
const maxFailedReads = 3

// malformedCallReminder tells the model why its reply was rejected and what a
// valid reply looks like. It repeats both accepted forms, because the observed
// failures are truncated tags and malformed JSON arguments.
const malformedCallReminder = `Your reply contained a tool call that could not be parsed. Reply with exactly one of:

1. A tool call with a complete tag and valid JSON arguments:
<tool name="search" args>{"query": "..."}</tool>
2. The final answer:
<answer>your answer here</answer>`

// Tool defines a callable tool available to the agent.
type Tool interface {
	Name() string
	Description() string
	Execute(ctx context.Context, args json.RawMessage) (string, error)
}

// Agent chains LLM calls with tool execution in a ReAct loop.
type Agent struct {
	client          llm.LLMClient
	searcher        index.Searcher
	tools           []Tool
	maxSteps        int
	contextBudget   int
	maxOutputTokens int
	stack           string
	history         []types.Message
	debug           io.Writer
}

// CreateAgent creates an Agent with the given LLM client and searcher.
// contextBudget bounds the accumulated message history sent to the LLM,
// derived from the machine's RAM and prefill throughput (internal/memory).
func CreateAgent(client llm.LLMClient, searcher index.Searcher, maxFileSize int, contextBudget int) *Agent {
	return &Agent{
		client:        client,
		searcher:      searcher,
		tools:         CreateDefaultTools(searcher, maxFileSize),
		maxSteps:      defaultMaxSteps,
		contextBudget: contextBudget,
	}
}

// projectRootSetter is implemented by tools that resolve paths against the
// project root.
type projectRootSetter interface {
	SetProjectRoot(root string)
}

// SetProjectRoot sets the project directory that file and search tools work
// in. Tools that do not touch the filesystem are left unchanged.
func (a *Agent) SetProjectRoot(root string) {
	for _, t := range a.tools {
		if setter, ok := t.(projectRootSetter); ok {
			setter.SetProjectRoot(root)
		}
	}
}

// SetMaxSteps overrides the default maximum number of reasoning steps.
func (a *Agent) SetMaxSteps(n int) {
	a.maxSteps = n
}

// SetMaxOutputTokens caps the tokens each LLM step may produce; 0 = no cap.
func (a *Agent) SetMaxOutputTokens(n int) {
	a.maxOutputTokens = n
}

// SetStack sets the detected project stack summary included in the system prompt.
func (a *Agent) SetStack(summary string) {
	a.stack = summary
}

// SetHistory sets prior conversation turns inserted after the system prompt.
// The slice is copied so a caller can reuse its buffer after the call.
func (a *Agent) SetHistory(history []types.Message) {
	a.history = append([]types.Message(nil), history...)
}

// chatOpts returns the options for a step, applying the output-token cap.
func (a *Agent) chatOpts() *llm.ChatOptions {
	if a.maxOutputTokens <= 0 {
		return nil
	}
	n := a.maxOutputTokens
	return &llm.ChatOptions{NumPredict: &n}
}

// Run executes the agent loop until the LLM produces an answer or max steps is reached.
func (a *Agent) Run(ctx context.Context, query string) (string, error) { //nolint:gocognit // flat protocol loop: parse call, else answer, else malformed retry
	messages := make([]types.Message, 0, 2+len(a.history))
	messages = append(messages, types.Message{Role: "system", Content: a.buildSystemPrompt()})
	messages = append(messages, a.history...)
	messages = append(messages, types.Message{Role: "user", Content: query})

	malformedCalls := 0
	unstructuredReplies := 0
	usedTool := false
	failedReads := 0
	for step := 0; step < a.maxSteps; step++ {
		messages = a.trimHistory(messages)

		start := time.Now()
		resp, err := a.client.Chat(ctx, messages, a.chatOpts())
		if err != nil {
			a.traceOutcome(fmt.Sprintf("llm error at step %d: %v", step, err))
			return "", fmt.Errorf("llm call at step %d: %w", step, err)
		}

		content := resp.Message.Content
		a.traceStep(step, messages, resp, time.Since(start))

		// A valid tool call wins over an <answer> in the same reply. The model
		// often writes the call and then promises the answer in the same
		// message instead of waiting for the result; returning that promise
		// drops a call that would have produced the data. The answer only
		// becomes final when the reply carries no call.
		toolCall, ok := parseToolCall(content)
		if ok {
			malformedCalls = 0
			unstructuredReplies = 0
			usedTool = true
			var stopErr error
			messages, failedReads, stopErr = a.runToolCall(ctx, toolCall, content, messages, failedReads)
			if stopErr != nil {
				return "", stopErr
			}
			continue
		}

		if answer := extractAnswer(content); answer != "" {
			// The answer itself can begin with an unclosed tool tag the model
			// pasted from its previous step (batch 1, unknown-minimum r3).
			// Returning it puts "<tool …>" on stdout, the C12 defect; ask for a
			// clean answer instead of executing the quoted call.
			if startsWithToolTag(answer) {
				messages, err = a.retryMalformedCall(messages, content, malformedCallReminder, "answer began with tool syntax; asked for a clean answer", &malformedCalls)
				if err != nil {
					return "", err
				}
				continue
			}
			a.traceOutcome("answer")
			return answer, nil
		}

		// No parsed call and no answer. A reply that still contains a call tag
		// outside <answer> is a parse failure the model can correct: quoting it
		// back as the answer puts "<tool …>" on stdout, which is the defect
		// C12 removes. Send the failure back instead, and fail the run if the
		// model repeats it, rather than looping to max steps or returning the
		// raw reply. Opening replies with no call tag at all are retried once
		// with the structured reply reminder; after a tool result, call-less
		// prose is accepted as-is (35 of the 39 call-less endings measured were
		// correct answers).
		if hasToolTagOutsideAnswer(content) {
			messages, err = a.retryMalformedCall(messages, content, malformedCallReminder, "unparseable tool call; asked for a valid one", &malformedCalls)
			if err != nil {
				return "", err
			}
			continue
		}

		if !usedTool {
			if next, retried := a.retryUnstructuredReply(messages, content, &unstructuredReplies); retried {
				messages = next
				continue
			}
		}

		a.traceOutcome("reply accepted without <answer>")
		return content, nil
	}

	a.traceOutcome(fmt.Sprintf("max steps (%d) reached", a.maxSteps))
	return "", fmt.Errorf("agent reached max steps (%d) without final answer", a.maxSteps)
}

func (a *Agent) buildSystemPrompt() string {
	var sb strings.Builder
	sb.WriteString("You are a code analysis agent. You have access to the following tools:\n\n")

	for _, tool := range a.tools {
		fmt.Fprintf(&sb, "- %s: %s\n", tool.Name(), tool.Description())
	}

	if a.stack != "" {
		fmt.Fprintf(&sb, "\nProject stack: %s\n", a.stack)
	}

	sb.WriteString(`
When the question asks which file defines or declares a symbol, call
find_definition with the bare symbol name (for example "Command") before
searching.

When the question asks who calls, uses, or references a symbol, call
find_references with the bare symbol name and read the call site before
naming a caller. Do not claim that no caller exists from a definition lookup.
When find_references lists callers, name every caller exactly as shown,
including the same caller at different call sites. Do not answer with only a
file or a line.

When the question names a file and asks which function in that file calls a
symbol, call find_references with the bare symbol name and "file" set to that
file. Answer only from that file-filtered callers result.

When the question asks which file calls a symbol, answer with the file path from
the call site exactly as shown, not only the caller name or file basename. After
find_references returns callers, answer from that result; do not call graph_query
action "callees" to confirm a caller question.

When the question asks what a symbol does or how it behaves, call
find_definition, then read_file the definition body and answer from that code.
A call site alone does not describe behavior.

When the question asks which function a symbol calls, call graph_query with
action "callees" and the bare function name; add "file" when the question names
one. Answer only from the callees result.

find_references returns callers: functions that call the named symbol, not the
functions the symbol calls. Never answer a "what does X call" question from
find_references; use graph_query action "callees" for outgoing calls.

When the question names a file and a symbol, pass that file from the question as
"file" to find_definition, find_references, or graph_query. Use the file named in
the question, never a different file. Omit "file" when the question names no
file; never guess or invent one.

For a question about which function a symbol calls, call graph_query with
action "callees" first, before any other tool. Do not call find_references for
outgoing calls.

Do not reply with only a plan. When you intend to use a tool, emit the <tool>
call in the same reply.

If find_definition begins with NO EXACT DEFINITION, the symbol is not defined in
the index. Begin your answer with "<name> is not defined in the index." Do not
name a file as its definition; search results for a similar name are not the
requested symbol. Exception: if the result says the file qualifier may be wrong,
call find_definition again without "file" before answering.

When you need to use a tool, respond with:
<tool name="tool_name" args>{"arg1": "value1"}</tool>

When you have the answer, respond with:
<answer>your final answer here</answer>

Always explain your reasoning. Use tools to gather information before answering.`)

	return sb.String()
}

// retryMalformedCall sends back a reply whose tool syntax did not parse, or
// fails the run once the consecutive malformed-call budget is exhausted.
func (a *Agent) retryMalformedCall(messages []types.Message, content, reminder, outcome string, malformedCalls *int) ([]types.Message, error) {
	(*malformedCalls)++
	if *malformedCalls > maxMalformedCalls {
		a.traceOutcome("unparseable tool call")
		return messages, fmt.Errorf("agent produced %d unparseable tool calls in a row; last reply: %s", *malformedCalls, snippet(content, 200))
	}
	a.traceOutcome(outcome)
	return append(messages,
		types.Message{Role: "assistant", Content: content},
		types.Message{Role: "user", Content: reminder},
	), nil
}

// retryUnstructuredReply sends a reply with no tool call and no <answer>
// block back with the structured reply reminder while the retry budget allows.
// It reports whether a retry was queued; false means the reply is accepted as
// prose.
func (a *Agent) retryUnstructuredReply(messages []types.Message, content string, replies *int) ([]types.Message, bool) {
	if *replies >= maxUnstructuredRetries {
		return messages, false
	}
	(*replies)++
	a.traceOutcome("reply had no tool call or <answer>; asked for a structured reply")
	return append(messages,
		types.Message{Role: "assistant", Content: content},
		types.Message{Role: "user", Content: unstructuredReplyReminder},
	), true
}

// runToolCall executes one tool call, records its outcome, and appends the
// result to the conversation. It returns the updated read-failure count and a
// fatal error when the read budget is exhausted.
func (a *Agent) runToolCall(ctx context.Context, call toolCall, content string, messages []types.Message, failedReads int) ([]types.Message, int, error) {
	toolStart := a.traceToolStart()
	result, err := a.executeTool(ctx, call)
	a.traceTool(call.Name, toolStart, err)
	if err != nil {
		result = fmt.Sprintf("Error: %v", err)
	}

	failedReads, stopErr := a.trackReadFailure(call, err, failedReads)
	if stopErr != nil {
		return messages, failedReads, stopErr
	}

	messages = append(messages,
		types.Message{Role: "assistant", Content: content},
		types.Message{Role: "user", Content: fmt.Sprintf("Tool result for %s:\n%s", call.Name, result)},
	)
	return messages, failedReads, nil
}

// trackReadFailure updates the consecutive read-failure count and reports
// whether the run must stop. An unreadable path is the model guessing: one
// failure is corrected by the near-match suggestion in the error, but a run of
// them burns the step budget (c12b/q4-r1: five invented reads, ten steps, no
// answer). A successful read resets the count, and two failures are allowed
// because c12b/q9-r1 recovered from exactly that shape.
func (a *Agent) trackReadFailure(call toolCall, err error, failedReads int) (int, error) {
	if call.Name != "read_file" {
		return failedReads, nil
	}
	if err == nil {
		return 0, nil
	}

	failedReads++
	if failedReads < maxFailedReads {
		return failedReads, nil
	}

	a.traceOutcome(fmt.Sprintf("stopped after %d failed reads", failedReads))
	return failedReads, fmt.Errorf("agent could not read %d files in a row; last error: %s",
		failedReads, snippet(err.Error(), 200))
}

// executeTool dispatches a parsed call to the tool that owns the name.
func (a *Agent) executeTool(ctx context.Context, call toolCall) (string, error) {
	for _, tool := range a.tools {
		if tool.Name() == call.Name {
			return tool.Execute(ctx, json.RawMessage(call.Args))
		}
	}
	return "", fmt.Errorf("unknown tool: %s", call.Name)
}

type toolCall struct {
	Name string
	Args string
}

// toolNamePattern matches a tool name inside the opening part of a tool tag.
// It accepts name="x", name=x and name x, because the model emits all three
// forms (e.g. tool_name=read_file, tool_name read_file).
var toolNamePattern = regexp.MustCompile(`name\s*(?:=\s*"?|\s+)([A-Za-z_][A-Za-z0-9_]*)`)

// parseToolCall extracts the first tool call from content. It accepts the
// documented <tool name="x" args>{...}</tool> form plus the variants the model
// actually emits: a missing </tool>, "args={...}", a stray extra brace after
// the JSON, a self-closing "/>", an unquoted or space-separated tool name, and
// XML-style attribute arguments where the model puts each argument on the tag
// instead of emitting a JSON object.
//
// Arguments are the first balanced JSON object after the tag, so braces and ">"
// inside JSON strings cannot truncate them. Anything that is not a balanced,
// valid JSON object or a set of XML attributes is rejected instead of being
// passed to a tool, and a truncated tag is rejected rather than sliced past
// its end.
func parseToolCall(content string) (toolCall, bool) {
	// Tool syntax the model quotes inside an <answer> is answer text, not a
	// call. Parsing it would execute a tool the model chose not to call.
	content = stripAnswer(content)

	start := strings.Index(content, "<tool")
	if start == -1 {
		return toolCall{}, false
	}
	header := content[start:]

	if open := strings.Index(header, "{"); open != -1 {
		if match := toolNamePattern.FindStringSubmatch(header[:open]); match != nil {
			if args, ok := jsonObject(header[open:]); ok {
				return toolCall{Name: match[1], Args: args}, true
			}
		}
	}
	if call, ok := parseToolAttributeCall(header); ok {
		return call, true
	}
	return parseToolBodyNameCall(header)
}

// parseToolBodyNameCall parses malformed forms where the model puts the tool
// name in the body of an empty <tool> tag instead of its name attribute:
//
//	<tool>find_definition</tool>{"name": "symbol"}
//	<tool>find_references args>{"name": "symbol"}</tool>
//	<tool>find_definition name="symbol" file="x.go"></tool>
//
// The name must be an identifier and the arguments must be one balanced valid
// JSON object or a non-empty set of key=value attributes.
func parseToolBodyNameCall(header string) (toolCall, bool) {
	const openTag = "<tool>"
	if !strings.HasPrefix(header, openTag) {
		return toolCall{}, false
	}
	rest := header[len(openTag):]
	closeAt := strings.Index(rest, "</tool>")
	if closeAt == -1 {
		return toolCall{}, false
	}
	body := strings.TrimSpace(rest[:closeAt])
	after := rest[closeAt+len("</tool>"):]

	nameEnd := leadingToolIdentifier(body)
	if nameEnd == 0 {
		return toolCall{}, false
	}
	name := body[:nameEnd]
	tail := strings.TrimSpace(body[nameEnd:])

	// <tool>NAME</tool>{...}
	if tail == "" {
		brace := strings.IndexByte(after, '{')
		if brace == -1 {
			return toolCall{}, false
		}
		args, ok := jsonObject(after[brace:])
		if !ok {
			return toolCall{}, false
		}
		return toolCall{Name: name, Args: args}, true
	}

	// <tool>NAME args>{...}</tool> and <tool>NAME>{...}</tool>
	jsonTail := strings.TrimPrefix(tail, "args")
	if jsonTail != tail {
		jsonTail = strings.TrimLeft(jsonTail, " \t\r\n")
		jsonTail = strings.TrimPrefix(jsonTail, "=")
		jsonTail = strings.TrimPrefix(jsonTail, ">")
		jsonTail = strings.TrimSpace(jsonTail)
	}
	if strings.HasPrefix(jsonTail, "{") {
		args, ok := jsonObject(jsonTail)
		if !ok {
			return toolCall{}, false
		}
		return toolCall{Name: name, Args: args}, true
	}

	// <tool>NAME key="value" ...</tool>
	attrs, ok := scanToolAttributes("<tool " + tail)
	if !ok {
		return toolCall{}, false
	}
	return toolCallFromAttributes(name, attrs)
}

// leadingToolIdentifier returns the length of the identifier prefix of s.
func leadingToolIdentifier(s string) int {
	if s == "" || !isToolIdentifierStart(s[0]) {
		return 0
	}
	end := 1
	for end < len(s) && isToolIdentifierByte(s[end]) {
		end++
	}
	return end
}

// isToolIdentifierStart reports whether b can start a tool identifier.
func isToolIdentifierStart(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// isToolIdentifierByte reports whether b can continue a tool identifier.
func isToolIdentifierByte(b byte) bool {
	return isToolIdentifierStart(b) || (b >= '0' && b <= '9')
}

// toolAttribute is one key="value" pair from a <tool ...> opening tag.
type toolAttribute struct {
	key   string
	value string
}

// parseToolAttributeCall parses the XML-attribute call form observed in E2E
// traces, where the model puts each argument on the tool tag instead of
// emitting a JSON object. The first name-like attribute is the tool name; any
// later name attribute is an argument, because the model emitted the tool name
// in "name" and then repeated "name" for the symbol. A tag with no argument
// attributes is rejected, preserving the malformed-call contract.
func parseToolAttributeCall(header string) (toolCall, bool) {
	end := strings.IndexByte(header, '>')
	if end == -1 {
		return toolCall{}, false
	}
	body := header[:end]
	if strings.ContainsRune(strings.TrimPrefix(body, "<tool"), '<') {
		return toolCall{}, false
	}
	attrs, ok := scanToolAttributes(body)
	if !ok {
		return toolCall{}, false
	}

	name := ""
	var argAttrs []toolAttribute
	for _, attr := range attrs {
		if name == "" && isToolNameAttribute(attr.key) {
			name = attr.value
			continue
		}
		argAttrs = append(argAttrs, attr)
	}
	return toolCallFromAttributes(name, argAttrs)
}

// toolCallFromAttributes builds a call from an explicit tool name and its
// argument attributes. A tag with no argument attributes is rejected.
func toolCallFromAttributes(name string, attrs []toolAttribute) (toolCall, bool) {
	args := make(map[string]string)
	for _, attr := range attrs {
		if attr.key == "args" {
			continue
		}
		args[attr.key] = attr.value
	}
	if name == "" || len(args) == 0 {
		return toolCall{}, false
	}
	encoded, err := json.Marshal(args)
	if err != nil {
		return toolCall{}, false
	}
	return toolCall{Name: name, Args: string(encoded)}, true
}

// isToolNameAttribute reports whether key names the tool. The existing JSON
// parser accepts name, tool_name and tool-name spellings.
func isToolNameAttribute(key string) bool {
	lower := strings.ToLower(key)
	return lower == "name" || strings.HasSuffix(lower, "_name") || strings.HasSuffix(lower, "-name")
}

// scanToolAttributes parses key=value attributes after the "<tool" tag name.
// It accepts quoted and unquoted values and rejects malformed tails so a
// truncated or garbage tag cannot be interpreted as a call.
func scanToolAttributes(body string) ([]toolAttribute, bool) {
	rest := strings.TrimPrefix(body, "<tool")
	var attrs []toolAttribute
	for {
		rest = strings.TrimLeft(rest, " \t\r\n")
		if rest == "" || rest == "/" {
			return attrs, true
		}
		keyEnd := 0
		for keyEnd < len(rest) && isToolAttributeKeyByte(rest[keyEnd]) {
			keyEnd++
		}
		if keyEnd == 0 {
			return nil, false
		}
		key := rest[:keyEnd]
		rest = strings.TrimLeft(rest[keyEnd:], " \t\r\n")
		if !strings.HasPrefix(rest, "=") {
			return nil, false
		}
		rest = strings.TrimLeft(rest[1:], " \t\r\n")
		if rest == "" {
			return nil, false
		}
		value, tail, ok := scanToolAttributeValue(rest)
		if !ok {
			return nil, false
		}
		attrs = append(attrs, toolAttribute{key: key, value: value})
		rest = tail
	}
}

// isToolAttributeKeyByte allows identifier and hyphen characters in an
// attribute key.
func isToolAttributeKeyByte(b byte) bool {
	return b == '_' || b == '-' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// scanToolAttributeValue reads one quoted or unquoted attribute value and
// returns the remainder of the tag.
func scanToolAttributeValue(rest string) (value, tail string, ok bool) {
	if rest[0] == '"' || rest[0] == '\'' {
		quote := rest[0]
		closing := strings.IndexByte(rest[1:], quote)
		if closing == -1 {
			return "", "", false
		}
		value = rest[1 : 1+closing]
		return value, rest[1+closing+1:], value != ""
	}
	end := strings.IndexAny(rest, " \t\r\n/")
	if end == -1 {
		value, tail = rest, ""
	} else {
		value, tail = rest[:end], rest[end:]
	}
	return value, tail, value != ""
}

// jsonObject returns the balanced JSON object at the start of s, ignoring
// braces inside string literals. It reports false if the object is unbalanced
// or not valid JSON.
func jsonObject(s string) (string, bool) {
	depth := 0
	inString := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				obj := s[:i+1]
				return obj, json.Valid([]byte(obj))
			}
		}
	}
	return "", false
}

// extractAnswer returns the text of every complete <answer>…</answer> block in
// order, joined by a space. The model sometimes splits one answer across two
// blocks: a lead-in sentence, then the value. Taking only the first block
// truncated the answer and dropped the file path (batch 2, def-legacy r2/r3).
func extractAnswer(content string) string {
	var parts []string
	rest := content
	for {
		start := strings.Index(rest, "<answer>")
		if start == -1 {
			break
		}
		rest = rest[start+len("<answer>"):]
		end := strings.Index(rest, "</answer>")
		if end == -1 {
			break
		}
		if part := strings.TrimSpace(rest[:end]); part != "" {
			parts = append(parts, part)
		}
		rest = rest[end+len("</answer>"):]
	}
	if len(parts) > 0 {
		if tail := strings.TrimSpace(rest); tail != "" && !strings.Contains(tail, "<tool") && !strings.Contains(tail, "<answer") && !strings.Contains(tail, "</answer") {
			parts = append(parts, tail)
		}
	}
	return strings.Join(parts, " ")
}

// startsWithToolTag reports whether an extracted answer begins with a tool tag
// rather than prose. Prose may quote the tag later ("Use <tool …> to search.");
// only a leading tag is treated as a malformed call attempt, because returning
// it puts the raw tag on stdout.
func startsWithToolTag(answer string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(answer)), "<tool")
}

// answerSpan returns the byte offsets of the first complete <answer>…</answer>
// block in content. It reports false when either tag is missing, which is the
// same condition extractAnswer uses, so a malformed answer block is never
// treated as answer text by one helper and as prose by the other.
func answerSpan(content string) (start, end int, ok bool) {
	start = strings.Index(content, "<answer>")
	if start == -1 {
		return 0, 0, false
	}
	closeAt := strings.Index(content[start:], "</answer>")
	if closeAt == -1 {
		return 0, 0, false
	}
	return start, start + closeAt + len("</answer>"), true
}

// stripAnswer returns content without its first complete <answer>…</answer>
// block. Callers that look for tool syntax use it so quoted syntax inside a
// final answer is not mistaken for a call.
func stripAnswer(content string) string {
	start, end, ok := answerSpan(content)
	if !ok {
		return content
	}
	return content[:start] + content[end:]
}

// hasToolTagOutsideAnswer reports whether content contains a "<tool" tag that
// is not part of an <answer> block. It separates a parse failure the model can
// correct from prose that happens to mention tools.
func hasToolTagOutsideAnswer(content string) bool {
	return strings.Contains(stripAnswer(content), "<tool")
}

// snippet shortens model output for an error message so a malformed reply
// cannot flood stdout. The cut is on a byte boundary and never splits a UTF-8
// rune: the reply may contain non-ASCII text.
func snippet(content string, max int) string {
	if len(content) <= max {
		return content
	}
	cut := max
	for cut > 0 && content[cut]&0xC0 == 0x80 {
		cut--
	}
	return content[:cut] + "…"
}

// trimHistory drops the oldest assistant/user tool-result pairs until the total
// message history fits the agent's context budget. The fixed prefix — the
// system prompt, the prior conversation and the current query — is always
// preserved. Pairs are removed from the front of the reasoning steps, so the
// most recent tool call and its result survive.
func (a *Agent) trimHistory(msgs []types.Message) []types.Message {
	fixed := 1 + len(a.history) + 1 // system + history + current query
	if len(msgs) <= fixed {
		return msgs
	}

	total := estimateMessageTokens(msgs)
	if total <= a.contextBudget {
		return msgs
	}

	drop := fixed
	for total > a.contextBudget && drop+1 < len(msgs) {
		total -= estimateMessageTokens(msgs[drop : drop+2])
		drop += 2
	}
	if drop == fixed {
		return msgs
	}

	out := make([]types.Message, 0, len(msgs)-(drop-fixed))
	out = append(out, msgs[:fixed]...)
	out = append(out, msgs[drop:]...)
	return out
}

// estimateMessageTokens sums the estimated token count of each message.
func estimateMessageTokens(msgs []types.Message) int {
	total := 0
	for _, m := range msgs {
		total += index.EstimateTokens(m.Content)
	}
	return total
}
