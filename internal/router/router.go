// Package router routes user queries through context assembly and LLM inference.
package router

import (
	"context"
	"fmt"
	"strings"
	"time"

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
	client  llm.OllamaClient
	loader  *llm.PromptLoader
	builder *index.ContextBuilder
	model   string
}

// NewRouter creates a Router from config and a Searcher.
func NewRouter(cfg *config.Config, searcher index.Searcher) *Router {
	timeout, err := time.ParseDuration(cfg.LLM.ChatTimeout)
	if err != nil {
		timeout = 30 * time.Second
	}
	client := llm.CreateOllamaClient(cfg.LLM.ChatModel, cfg.LLM.OllamaURL, timeout)
	loader := llm.CreatePromptLoader(cfg.LLM.PromptDir)
	builder := index.CreateContextBuilder(searcher)
	return &Router{
		client:  client,
		loader:  loader,
		builder: builder,
		model:   cfg.LLM.ChatModel,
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

	return &RouteResult{
		Response:   resp.Message.Content,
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
		Response:   fullResponse.String(),
		Context:    ctxResult,
		TokensUsed: 0,
	}, nil
}
