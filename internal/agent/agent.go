// Package agent provides a multi-step reasoning agent that chains LLM calls with tool execution.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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
	client   llm.OllamaClient
	searcher index.Searcher
	tools    []Tool
	maxSteps int
}

// CreateAgent creates an Agent with the given LLM client and searcher.
func CreateAgent(client llm.OllamaClient, searcher index.Searcher, maxFileSize int) *Agent {
	return &Agent{
		client:   client,
		searcher: searcher,
		tools:    CreateDefaultTools(searcher, maxFileSize),
		maxSteps: defaultMaxSteps,
	}
}

// SetMaxSteps overrides the default maximum number of reasoning steps.
func (a *Agent) SetMaxSteps(n int) {
	a.maxSteps = n
}

// Run executes the agent loop until the LLM produces an answer or max steps is reached.
func (a *Agent) Run(ctx context.Context, query string) (string, error) {
	messages := []types.Message{
		{Role: "system", Content: a.buildSystemPrompt()},
		{Role: "user", Content: query},
	}

	for step := 0; step < a.maxSteps; step++ {
		resp, err := a.client.Chat(ctx, messages, nil)
		if err != nil {
			return "", fmt.Errorf("llm call at step %d: %w", step, err)
		}

		content := resp.Message.Content

		if answer := extractAnswer(content); answer != "" {
			return answer, nil
		}

		toolCall, ok := parseToolCall(content)
		if !ok {
			return content, nil
		}

		result, err := a.executeTool(ctx, toolCall)
		if err != nil {
			result = fmt.Sprintf("Error: %v", err)
		}

		messages = append(messages, types.Message{Role: "assistant", Content: content})
		messages = append(messages, types.Message{Role: "user", Content: fmt.Sprintf("Tool result for %s:\n%s", toolCall.Name, result)})
	}

	return "", fmt.Errorf("agent reached max steps (%d) without final answer", a.maxSteps)
}

func (a *Agent) buildSystemPrompt() string {
	var sb strings.Builder
	sb.WriteString("You are a code analysis agent. You have access to the following tools:\n\n")

	for _, tool := range a.tools {
		fmt.Fprintf(&sb, "- %s: %s\n", tool.Name(), tool.Description())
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
