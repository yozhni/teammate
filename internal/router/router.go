// Package router routes user queries through context assembly and LLM inference.
package router

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yozhni/teammate/internal/agent"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/memory"
	"github.com/yozhni/teammate/internal/types"
)

const defaultTopK = 8

// RouteResult holds the result of a routed query.
type RouteResult struct {
	Response   string
	Context    *index.Context
	TokensUsed int
}

// Router routes user queries through context assembly and LLM inference.
type Router struct {
	client          llm.LLMClient
	loader          *llm.PromptLoader
	builder         *index.ContextBuilder
	model           string
	maxFileSize     int
	agentBudget     int
	maxOutputTokens int
	history         []types.Message
	debug           io.Writer
	projectRoot     string
	agentClient     llm.LLMClient
}

// CreateRouter creates a Router from config and a Searcher. stackPath is the
// path to the persisted project stack file (see index.StackFilePath); pass an
// empty string when unavailable.
func CreateRouter(cfg *config.Config, searcher index.Searcher, stackPath string) (*Router, error) {
	client, err := llm.CreateChatClient(cfg, memory.NumCtxForConfig(cfg))
	if err != nil {
		return nil, fmt.Errorf("create chat client: %w", err)
	}
	loader := llm.CreatePromptLoader(cfg.LLM.PromptDir)
	builder := index.CreateContextBuilder(searcher)
	builder.SetStackPath(stackPath)
	agentClient, err := createAgentClient(cfg)
	if err != nil {
		return nil, err
	}
	return &Router{
		client:          client,
		agentClient:     agentClient,
		loader:          loader,
		builder:         builder,
		model:           cfg.LLM.ChatModel,
		maxFileSize:     cfg.Parser.MaxFileSize,
		agentBudget:     deriveAgentBudget(cfg),
		maxOutputTokens: cfg.LLM.MaxOutputTokens,
	}, nil
}

// chatOpts returns the options for a chat request, applying the configured
// output-token cap (0 = no cap).
func (r *Router) chatOpts() *llm.ChatOptions {
	if r.maxOutputTokens <= 0 {
		return nil
	}
	n := r.maxOutputTokens
	return &llm.ChatOptions{NumPredict: &n}
}

// deriveAgentBudget computes the agent's context-history budget, clamped to
// the effective num_ctx so no prompt can be silently truncated.
func deriveAgentBudget(cfg *config.Config) int {
	budget, err := memory.AgentBudget(cfg.LLM.NumCtx, memory.DefaultOutputHeadroom, memory.FromConfig(cfg))
	if err != nil {
		return memory.MinAgentBudget
	}
	if cfg.LLM.NumCtx > 0 && budget > cfg.LLM.NumCtx {
		budget = cfg.LLM.NumCtx
	}
	if eff := memory.NumCtxForConfig(cfg); budget > eff {
		budget = eff
	}
	return budget
}

// SetHistory sets prior conversation turns inserted after the system prompt.
func (r *Router) SetHistory(history []types.Message) {
	r.history = history
}

// agentChatConfig returns a copy of cfg that uses the agent model and the
// agent model timeout. The timeout is applied even when the model is shared,
// because agent.model_timeout is documented for the multi-step agent.
func agentChatConfig(cfg *config.Config) *config.Config {
	agentCfg := *cfg
	if cfg.LLM.AgentModel != "" && cfg.LLM.AgentModel != cfg.LLM.ChatModel {
		agentCfg.LLM.ChatModel = cfg.LLM.AgentModel
	}
	if timeout, err := cfg.Agent.ModelTimeoutDuration(); err == nil {
		agentCfg.LLM.ChatTimeout = timeout.String()
	}
	return &agentCfg
}

// createAgentClient builds the chat client used for agent runs. It returns nil
// when the agent would use the same model and timeout as single-turn queries.
func createAgentClient(cfg *config.Config) (llm.LLMClient, error) {
	agentCfg := agentChatConfig(cfg)
	if agentCfg.LLM.ChatModel == cfg.LLM.ChatModel && agentCfg.LLM.ChatTimeout == cfg.LLM.ChatTimeout {
		return nil, nil
	}
	client, err := llm.CreateChatClient(agentCfg, memory.NumCtxForConfig(agentCfg))
	if err != nil {
		return nil, fmt.Errorf("create agent chat client: %w", err)
	}
	return client, nil
}

// SetProjectRoot sets the absolute project directory the agent's tools work in.
func (r *Router) SetProjectRoot(root string) {
	r.projectRoot = root
}

// SetDebug writes a per-step agent trace to w for RouteAgent. Pass nil to turn it off.
func (r *Router) SetDebug(w io.Writer) {
	r.debug = w
}

// withHistory inserts prior turns between the system message and the final
// user message (the current query).
func withHistory(messages []types.Message, history []types.Message) []types.Message {
	if len(history) == 0 || len(messages) < 2 {
		return messages
	}
	out := make([]types.Message, 0, len(messages)+len(history))
	out = append(out, messages[0])
	out = append(out, history...)
	out = append(out, messages[1:]...)
	return out
}

// Route processes a user query through context assembly and LLM.
func (r *Router) Route(ctx context.Context, query string, promptName string) (*RouteResult, error) {
	template, err := r.loader.Load(promptName)
	if err != nil {
		return nil, fmt.Errorf("load prompt %s: %w", promptName, err)
	}

	ctxResult, err := r.builder.BuildMessages(ctx, query, defaultTopK, template)
	if err != nil {
		return nil, fmt.Errorf("build context: %w", err)
	}
	ctxResult.Messages = withHistory(ctxResult.Messages, r.history)

	resp, err := r.client.Chat(ctx, ctxResult.Messages, r.chatOpts())
	if err != nil {
		return nil, fmt.Errorf("llm chat: %w", err)
	}

	verifiedResponse := verifyReferences(resp.Message.Content)

	return &RouteResult{
		Response:   verifiedResponse,
		Context:    ctxResult,
		TokensUsed: resp.EvalCount,
	}, nil
}

// RouteStream processes a query with streaming response.
func (r *Router) RouteStream(ctx context.Context, query string, promptName string, onChunk func(string) bool) (*RouteResult, error) {
	template, err := r.loader.Load(promptName)
	if err != nil {
		return nil, fmt.Errorf("load prompt %s: %w", promptName, err)
	}

	ctxResult, err := r.builder.BuildMessages(ctx, query, defaultTopK, template)
	if err != nil {
		return nil, fmt.Errorf("build context: %w", err)
	}
	ctxResult.Messages = withHistory(ctxResult.Messages, r.history)

	var fullResponse strings.Builder
	err = r.client.ChatStream(ctx, ctxResult.Messages, r.chatOpts(), func(resp llm.ChatResponse) bool {
		fullResponse.WriteString(resp.Message.Content)
		return onChunk(resp.Message.Content)
	})
	if err != nil {
		return nil, fmt.Errorf("llm stream: %w", err)
	}

	return &RouteResult{
		Response:   verifyReferences(fullResponse.String()),
		Context:    ctxResult,
		TokensUsed: 0,
	}, nil
}

// RouteAgent runs the multi-step agent to answer a query.
func (r *Router) RouteAgent(ctx context.Context, query string) (*RouteResult, error) {
	client := r.client
	if r.agentClient != nil {
		client = r.agentClient
	}
	a := agent.CreateAgent(client, r.builder.Searcher(), r.maxFileSize, r.agentBudget)
	a.SetMaxOutputTokens(r.maxOutputTokens)
	a.SetDebug(r.debug)
	a.SetProjectRoot(r.projectRoot)
	a.SetStack(r.builder.StackSummary())
	a.SetHistory(r.history)
	answer, err := a.Run(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("agent run: %w", err)
	}

	return &RouteResult{
		Response:   answer,
		TokensUsed: 0,
	}, nil
}

// knownSourceExts lists file extensions that are valid source code references.
var knownSourceExts = regexp.MustCompile(`\.(go|py|js|ts|jsx|tsx|rs|java|kt|rb|php|cs|swift|dart|c|cpp|h|hpp|lua|sh|yaml|yml|json|toml|sql|md)`)

// refTagPattern matches <ref path="..." line="N"/> tags from structured LLM output.
var refTagPattern = regexp.MustCompile(`<ref\s+path="([^"]+)"\s+line="(\d+)"(?:\s+endLine="(\d+)")?\s*/>`)

// fileRefPattern matches bare file:line references in natural language (e.g., "auth.go:10").
// Requires a known source file extension to reduce false positives (URLs, etc.).
var fileRefPattern = regexp.MustCompile(`([^\s:]+` + knownSourceExts.String() + `):(\d+)(?:-(\d+))?`)

// fileRef represents a parsed file reference with path and line range.
type fileRef struct {
	path    string
	line    int
	endLine int
}

// parseLineNum parses a line number string, returning 0 on failure.
func parseLineNum(s string) int {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return 0
	}
	return n
}

// extractRefs collects all file references from both <ref> tags and bare patterns.
func extractRefs(response string) []fileRef {
	tagMatches := refTagPattern.FindAllStringSubmatch(response, -1)
	bareMatches := fileRefPattern.FindAllStringSubmatch(response, -1)
	refs := make([]fileRef, 0, len(tagMatches)+len(bareMatches))
	for _, m := range tagMatches {
		refs = append(refs, fileRef{
			path:    m[1],
			line:    parseLineNum(m[2]),
			endLine: parseLineNum(m[3]),
		})
	}
	for _, m := range bareMatches {
		refs = append(refs, fileRef{
			path:    m[1],
			line:    parseLineNum(m[2]),
			endLine: parseLineNum(m[3]),
		})
	}
	return refs
}

// verifyFileExistence checks which referenced files don't exist on disk.
func verifyFileExistence(refs []fileRef) []string {
	var invalid []string
	seen := make(map[string]bool)
	for _, ref := range refs {
		if seen[ref.path] {
			continue
		}
		seen[ref.path] = true
		cleaned := filepath.Clean(ref.path)
		if strings.Contains(cleaned, "..") {
			continue
		}
		if _, err := os.Stat(cleaned); os.IsNotExist(err) {
			invalid = append(invalid, ref.path)
		}
	}
	return invalid
}

// verifyReferences checks if file references in the LLM response actually exist.
// It validates both structured <ref> tags and bare file:line patterns.
func verifyReferences(response string) string {
	refs := extractRefs(response)
	if len(refs) == 0 {
		return response
	}

	invalid := verifyFileExistence(refs)
	if len(invalid) == 0 {
		return response
	}

	var sb strings.Builder
	sb.WriteString(response)
	sb.WriteString("\n\nSome references could not be verified:\n")
	for _, p := range invalid {
		fmt.Fprintf(&sb, "- %s \u2014 file not found\n", p)
	}
	return sb.String()
}
