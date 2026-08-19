// Package memory derives LLM context limits from the machine's available RAM.
//
// Two hardcoded limits used to be shipped as constants: an 8000-token agent
// budget and an 8192 num_ctx, both sized for an 8GB M1. This package replaces
// them with a per-machine calculation: the largest context window whose KV
// cache fits alongside the resident model, and a safe agent budget below it.
package memory

import (
	"errors"

	"github.com/yozhni/teammate/internal/config"
)

// Model facts — fixed by the qwen2.5-coder:7b architecture or measured on the
// reference 8GB M1. Do not tune; change with the default model.
const (
	// KVBytesPerToken is the KV-cache size per context token for qwen2 7B:
	// 2 (K+V) * 28 layers * 4 KV heads * 128 head dim * 2 bytes (fp16).
	// Ollama also keeps prompt/eval graph buffers, so this is a lower bound.
	KVBytesPerToken = 56 * 1024 // 57344 bytes

	// MaxSupportedNumCtx caps the window at the model's supported context length.
	// qwen2.5-coder:7b supports 32768; other models may differ.
	MaxSupportedNumCtx = 32768

	// DefaultPrefillTokensPerSec is the measured warm prefill throughput on
	// the reference 8GB M1 (teamMate.md investigation: 208-224 tok/s).
	DefaultPrefillTokensPerSec = 220

	// DefaultModelBytes approximates the resident size of the default chat
	// model qwen2.5-coder:7b (Q4_K_M). The RAM ceiling rarely binds for 7B
	// models; it matters for 13B/32B or low-memory machines, where users
	// should set memory_mb and num_ctx explicitly.
	DefaultModelBytes = uint64(5046586573) // 4.7 GiB (qwen2.5-coder:7b Q4_K_M)
)

// Safety floors and latency knobs — configurable defaults, not model facts.
// Each maps to a user-facing config field that overrides it.
const (
	// OSReserveBytes reserves memory for the OS and other applications on top of
	// the resident model weights. Users with heavy co-tenants can raise it via
	// the memory_mb config override instead of relying on transient free memory.
	OSReserveBytes = 1 << 30 // 1 GiB

	// MinNumCtx is the smallest window we ever derive; below this the model
	// cannot usefully answer and the fallback budget is used instead.
	MinNumCtx = 1024

	// MinAgentBudget is the smallest context budget we hand to the agent.
	MinAgentBudget = 512

	// DefaultOutputHeadroom reserves tokens for system prompt + generated
	// output, so a full budget never leaves zero room for the answer.
	DefaultOutputHeadroom = 2048

	// DefaultMaxPrefillSeconds bounds prefill time per agent step; overridden
	// by the max_prefill_secs config field.
	DefaultMaxPrefillSeconds = 40
)

// ErrUndetectable is returned when RAM cannot be determined for the platform.
var ErrUndetectable = errors.New("memory not detectable on this system")

// ErrUnsupported is returned when the requested virtual-memory query is not
// implemented on this platform. The go-osstat fallback (runtime.GOOS) surfaces
// this through TotalBytes for platforms it does not cover.
var ErrUnsupported = errors.New("memory query not implemented for this platform")

// Config describes what the system can hold in memory alongside the model.
type Config struct {
	// AvailableBytes is the physical memory available for the model plus KV
	// cache. FromConfig fills it with the machine's total RAM (TotalBytes),
	// or a memory_mb override. Zero means RAM could not be detected.
	AvailableBytes uint64
	// ModelBytes is the resident model size (weights on disk).
	ModelBytes uint64
	// PrefillTokensPerSec is the measured warm prompt-processing throughput.
	// Zero falls back to DefaultPrefillTokensPerSec.
	PrefillTokensPerSec int
	// MaxPrefillSeconds is the target upper bound on prefill time per request.
	// Zero falls back to DefaultMaxPrefillSeconds.
	MaxPrefillSeconds int
}

// MaxNumCtx computes the largest context window whose KV cache fits in the
// available RAM given the resident model. It returns ErrUndetectable when RAM
// could not be determined, and an error when the model itself cannot fit
// alongside the OS reserve.
func MaxNumCtx(cfg Config) (int, error) {
	if cfg.AvailableBytes == 0 {
		return 0, ErrUndetectable
	}
	kvQuota := int64(cfg.AvailableBytes) - int64(cfg.ModelBytes) - int64(OSReserveBytes)
	if kvQuota <= 0 {
		return 0, errors.New("model plus OS reserve exceeds available memory")
	}

	numCtx := uint64(kvQuota) / KVBytesPerToken
	if numCtx > MaxSupportedNumCtx {
		numCtx = MaxSupportedNumCtx
	}
	if numCtx < MinNumCtx {
		return 0, errors.New("available memory below minimum usable context")
	}
	return int(numCtx), nil
}

// PrefillNumCtx bounds the context window so prefill stays within
// MaxPrefillSeconds at the measured throughput. This is the latency constraint
// a pure RAM derivation misses: on an 8GB M1 a 7B model fits a 32768 window in
// memory, but prefill at ~220 tok/s would take 150s, not the ~40s target.
func PrefillNumCtx(cfg Config) int {
	tps := cfg.PrefillTokensPerSec
	if tps <= 0 {
		tps = DefaultPrefillTokensPerSec
	}
	secs := cfg.MaxPrefillSeconds
	if secs <= 0 {
		secs = DefaultMaxPrefillSeconds
	}
	numCtx := tps * secs
	if numCtx > MaxSupportedNumCtx {
		return MaxSupportedNumCtx
	}
	if numCtx < MinNumCtx {
		return MinNumCtx
	}
	return numCtx
}

// EffectiveNumCtx is the smaller of the RAM ceiling and the prefill-latency
// ceiling: the highest window that is both safe in memory and fast enough.
func EffectiveNumCtx(cfg Config) (int, error) {
	memCtx, err := MaxNumCtx(cfg)
	if err != nil {
		return 0, err
	}
	prefillCtx := PrefillNumCtx(cfg)
	if prefillCtx < memCtx {
		return prefillCtx, nil
	}
	return memCtx, nil
}

// AgentBudget derives the agent's context history budget below a context
// window, reserving headroom for the system prompt and generated output.
// If numCtx is 0 the effective num_ctx is derived from cfg (RAM + throughput).
func AgentBudget(numCtx int, outputHeadroom int, cfg Config) (int, error) {
	var err error
	if numCtx <= 0 {
		numCtx, err = EffectiveNumCtx(cfg)
		if err != nil {
			return 0, err
		}
	}
	if outputHeadroom <= 0 {
		outputHeadroom = DefaultOutputHeadroom
	}
	budget := numCtx - outputHeadroom
	if budget < MinAgentBudget {
		return MinAgentBudget, nil
	}
	return budget, nil
}

// TotalBytes reports the machine's total physical memory, used as the basis
// for deriving context limits. Total is chosen over transient available/free
// so the budget is deterministic per machine: free varies with the resident
// model and OS caches, which would produce a different budget on every run.
// Users needing headroom for other applications can override via config.
func TotalBytes() (uint64, error) {
	return totalBytes()
}

// FromConfig builds the derivation inputs from configuration, detecting RAM
// when memory_mb is 0 and applying defaults for throughput and model size.
func FromConfig(cfg *config.Config) Config {
	avail := uint64(cfg.LLM.MemoryMB) * (1 << 20)
	if avail == 0 {
		if total, err := TotalBytes(); err == nil {
			avail = total
		}
	}
	return Config{
		AvailableBytes:      avail,
		ModelBytes:          DefaultModelBytes,
		PrefillTokensPerSec: cfg.LLM.PrefillTokensPerSec,
		MaxPrefillSeconds:   cfg.LLM.MaxPrefillSeconds,
	}
}

// NumCtxForConfig returns the context window for requests, combining an
// explicit config override with the memory-derived optimum:
//
//   - cfg.LLM.NumCtx > 0 (explicit override): returned as-is, but never above
//     the RAM ceiling — an explicit window above what the KV cache fits risks
//     OOM/swap and is clamped down. Prefill latency is NOT part of this clamp:
//     an explicit value is the user accepting that latency.
//   - cfg.LLM.NumCtx == 0: the derived optimum, min(RAM ceiling, prefill
//     ceiling).
//   - RAM undetectable with an explicit value: the explicit value is trusted.
//   - RAM undetectable with no explicit value: MinNumCtx as a safe floor.
func NumCtxForConfig(cfg *config.Config) int {
	memCfg := FromConfig(cfg)
	memCtx, memErr := MaxNumCtx(memCfg)
	if cfg.LLM.NumCtx > 0 {
		if memErr != nil {
			return cfg.LLM.NumCtx
		}
		if cfg.LLM.NumCtx < memCtx {
			return cfg.LLM.NumCtx
		}
		return memCtx
	}
	if memErr != nil {
		return MinNumCtx
	}
	prefillCtx := PrefillNumCtx(memCfg)
	if prefillCtx < memCtx {
		return prefillCtx
	}
	return memCtx
}
