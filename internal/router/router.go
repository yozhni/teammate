// Package router routes user queries through context assembly and LLM inference.
package router

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yozhni/teammate/internal/agent"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/llm"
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
	client      llm.OllamaClient
	loader      *llm.PromptLoader
	builder     *index.ContextBuilder
	model       string
	maxFileSize int
}

// CreateRouter creates a Router from config and a Searcher.
func CreateRouter(cfg *config.Config, searcher index.Searcher) *Router {
	timeout, err := time.ParseDuration(cfg.LLM.ChatTimeout)
	if err != nil {
		timeout = 30 * time.Second
	}
	client := llm.CreateOllamaClient(cfg.LLM.ChatModel, cfg.LLM.OllamaURL, timeout)
	loader := llm.CreatePromptLoader(cfg.LLM.PromptDir)
	builder := index.CreateContextBuilder(searcher)
	return &Router{
		client:      client,
		loader:      loader,
		builder:     builder,
		model:       cfg.LLM.ChatModel,
		maxFileSize: cfg.Parser.MaxFileSize,
	}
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

	resp, err := r.client.Chat(ctx, ctxResult.Messages, nil)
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

	var fullResponse strings.Builder
	err = r.client.ChatStream(ctx, ctxResult.Messages, nil, func(resp llm.ChatResponse) bool {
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
	a := agent.CreateAgent(r.client, r.builder.Searcher(), r.maxFileSize)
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
