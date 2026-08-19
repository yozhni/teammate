package integration

import (
	"context"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/memory"
	"github.com/yozhni/teammate/internal/types"
	"github.com/yozhni/teammate/tests/testhelper"
)

// numPredict caps the warm query's output so generation time is deterministic.
const numPredict = 100

// streamChat runs a streaming chat and returns the final done chunk, which
// carries the generation metrics. Streaming is the path production queries
// use (RouteStream → ChatStream, idle-timeout instead of a total deadline),
// so the latency assertion validates the same code path real usage hits.
func streamChat(t *testing.T, client llm.OllamaClient, messages []types.Message, opts *llm.ChatOptions) *llm.ChatResponse {
	t.Helper()
	var resp llm.ChatResponse
	err := client.ChatStream(context.Background(), messages, opts, func(chunk llm.ChatResponse) bool {
		if chunk.Done {
			resp = chunk
		}
		return true
	})
	if err != nil {
		t.Fatalf("streaming chat: %v", err)
	}
	return &resp
}

// TestWarmQueryLatency verifies that a warm (resident) query loads the model
// quickly and generates within the configured eval budget. This is a live test:
// it requires a running Ollama and a pulled model, and the priming query pays
// the cold-load cost (~30s), so it is intentionally excluded from the fast
// pre-commit unit path.
func TestWarmQueryLatency(t *testing.T) {
	if !testhelper.OllamaInstalled() || !testhelper.OllamaRunning() {
		t.Skip("Ollama not installed or not running, skipping live latency test")
	}

	cfg, err := config.Load(config.FindConfigFile("."))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.LLM.ChatModel == "" {
		t.Skip("no chat model configured")
	}

	testhelper.EnsureModel(t, cfg.LLM.ChatModel)

	timeout, err := time.ParseDuration(cfg.LLM.ChatTimeout)
	if err != nil {
		timeout = 30 * time.Second
	}
	numCtx := memory.NumCtxForConfig(cfg)
	client := llm.CreateOllamaClient(cfg.LLM.ChatModel, cfg.LLM.OllamaURL, timeout, cfg.LLM.KeepAlive, numCtx)

	warmLoadBudget, err := time.ParseDuration(cfg.Latency.WarmLoad)
	if err != nil {
		warmLoadBudget = 2 * time.Second
	}
	evalBudget, err := time.ParseDuration(cfg.Latency.Eval)
	if err != nil {
		evalBudget = 10 * time.Second
	}

	// Priming query: pays the cold-load cost so the measured query is warm.
	predict := numPredict
	priming := streamChat(t, client, []types.Message{
		{Role: "system", Content: "You are a test assistant. Reply concisely."},
		{Role: "user", Content: "Reply with the single word: warm"},
	}, &llm.ChatOptions{NumPredict: &predict})
	t.Log("priming query done; model should now be resident")

	start := time.Now()
	resp := streamChat(t, client, []types.Message{
		{Role: "system", Content: "You are a test assistant. Reply concisely."},
		{Role: "user", Content: "Explain what a cache is in one short sentence."},
	}, &llm.ChatOptions{NumPredict: &predict})
	wall := time.Since(start)

	loadDur := time.Duration(resp.LoadDuration)
	evalDur := time.Duration(resp.EvalDuration)
	tokensPerSec := float64(0)
	if resp.EvalDuration > 0 {
		tokensPerSec = float64(resp.EvalCount) / (evalDur.Seconds())
	}
	primingToksPerSec := float64(0)
	if priming.EvalDuration > 0 {
		primingToksPerSec = float64(priming.EvalCount) / (time.Duration(priming.EvalDuration).Seconds())
	}

	t.Logf("wall=%s load_duration=%s eval_duration=%s eval_count=%d (%0.1f tok/s) priming=%0.1f tok/s",
		wall, loadDur, evalDur, resp.EvalCount, tokensPerSec, primingToksPerSec)

	if loadDur >= warmLoadBudget {
		t.Errorf("model not warm: load_duration=%s, want < %s (cold load walks through the fix)",
			loadDur, warmLoadBudget)
	}

	const contentionFloor = 5.0 // tok/s; below this the machine is under parallel pressure
	if evalDur > evalBudget {
		if primingToksPerSec < contentionFloor {
			t.Logf("priming throughput %0.1f tok/s below contention floor %0.1f; "+
				"skipping hard eval assert (generation is contention-sensitive) but observed %s > budget %s",
				primingToksPerSec, contentionFloor, evalDur, evalBudget)
			return
		}
		t.Errorf("generation exceeded budget: %s, want <= %s (idle throughput %0.1f tok/s)",
			evalDur, evalBudget, primingToksPerSec)
	}
}
