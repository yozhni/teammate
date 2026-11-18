// Package agent provides a multi-step reasoning agent that chains LLM calls with tool execution.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/types"
)

const defaultMaxSteps = 10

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

// chatOpts returns the options for a step, applying the output-token cap.
func (a *Agent) chatOpts() *llm.ChatOptions {
	if a.maxOutputTokens <= 0 {
		return nil
	}
	n := a.maxOutputTokens
	return &llm.ChatOptions{NumPredict: &n}
}

// Run executes the agent loop until the LLM produces an answer or max steps is reached.
func (a *Agent) Run(ctx context.Context, query string) (string, error) {
	messages := []types.Message{
		{Role: "system", Content: a.buildSystemPrompt()},
		{Role: "user", Content: query},
	}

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

		if answer := extractAnswer(content); answer != "" {
			a.traceOutcome("answer")
			return answer, nil
		}

		toolCall, ok := parseToolCall(content)
		if !ok {
			a.traceOutcome("reply accepted without <answer>")
			return content, nil
		}

		toolStart := a.traceToolStart()
		result, err := a.executeTool(ctx, toolCall)
		a.traceTool(toolCall.Name, toolStart, err)
		if err != nil {
			result = fmt.Sprintf("Error: %v", err)
		}

		messages = append(messages, types.Message{Role: "assistant", Content: content})
		messages = append(messages, types.Message{Role: "user", Content: fmt.Sprintf("Tool result for %s:\n%s", toolCall.Name, result)})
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
When you need to use a tool, respond with:
<tool name="tool_name" args>{"arg1": "value1"}</tool>

When you have the answer, respond with:
<answer>your final answer here</answer>

Always explain your reasoning. Use tools to gather information before answering.`)

	return sb.String()
}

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

func parseToolCall(content string) (toolCall, bool) {
	start := strings.Index(content, "<tool")
	end := strings.Index(content, "</tool>")
	if start == -1 || end == -1 {
		return toolCall{}, false
	}

	tag := content[start : end+len("</tool>")]

	nameStart := strings.Index(tag, "name=\"")
	if nameStart == -1 {
		return toolCall{}, false
	}
	nameStart += len("name=\"")
	nameEnd := strings.Index(tag[nameStart:], "\"")
	if nameEnd == -1 {
		return toolCall{}, false
	}
	name := tag[nameStart : nameStart+nameEnd]

	argsStart := strings.Index(tag, ">")
	argsEnd := strings.Index(tag, "</tool>")
	if argsStart == -1 || argsEnd == -1 {
		return toolCall{}, false
	}
	args := strings.TrimSpace(tag[argsStart+1 : argsEnd])

	return toolCall{Name: name, Args: args}, true
}

func extractAnswer(content string) string {
	start := strings.Index(content, "<answer>")
	end := strings.Index(content, "</answer>")
	if start == -1 || end == -1 {
		return ""
	}
	return strings.TrimSpace(content[start+len("<answer>") : end])
}

// trimHistory drops oldest assistant/user tool-result pairs until the total
// message history fits the agent's context budget. The system prompt
// (index 0) and the user query (index 1) are always preserved. Pairs are
// removed in order, so the most recent reasoning context survives.
func (a *Agent) trimHistory(msgs []types.Message) []types.Message {
	if len(msgs) <= 2 {
		return msgs
	}

	total := estimateMessageTokens(msgs)
	if total <= a.contextBudget {
		return msgs
	}

	keep := 2
	for total > a.contextBudget && keep+1 < len(msgs) {
		total -= estimateMessageTokens(msgs[keep : keep+2])
		keep += 2
	}
	return msgs[:keep]
}

// estimateMessageTokens sums the estimated token count of each message.
func estimateMessageTokens(msgs []types.Message) int {
	total := 0
	for _, m := range msgs {
		total += index.EstimateTokens(m.Content)
	}
	return total
}
