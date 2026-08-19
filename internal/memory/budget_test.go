package memory

import (
	"testing"

	"github.com/yozhni/teammate/internal/config"
)

// qwen7bModelBytes approximates the resident size of qwen2.5-coder:7b Q4.
const qwen7bModelBytes = uint64(5046586573) // 4.7 GiB

func TestMaxNumCtx(t *testing.T) {
	tests := []struct {
		name    string
		avail   uint64
		model   uint64
		want    int
		wantErr bool
	}{
		{
			name:  "8GB with 4.7GB model",
			avail: 8 << 30,
			model: qwen7bModelBytes,
			want:  32768, // 2.3GB KV quota supports far more than the model max
		},
		{
			name:  "16GB with 4.7GB model",
			avail: 16 << 30,
			model: qwen7bModelBytes,
			want:  32768, // capped at model max
		},
		{
			name:  "32GB with big model",
			avail: 32 << 30,
			model: uint64(13 * (1 << 30)),
			want:  32768,
		},
		{
			name:    "4GB with 4.7GB model",
			avail:   4 << 30,
			model:   qwen7bModelBytes,
			wantErr: true, // OS reserve on top of model exceeds available
		},
		{
			name:    "model larger than available",
			avail:   4 << 30,
			model:   7 << 30,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MaxNumCtx(Config{AvailableBytes: tt.avail, ModelBytes: tt.model})
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %d", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected %d, got %d", tt.want, got)
			}
		})
	}
}

func TestPrefillNumCtx(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want int
	}{
		{name: "reference 220 tok/s x 40s", cfg: Config{PrefillTokensPerSec: 220, MaxPrefillSeconds: 40}, want: 8800},
		{name: "faster hardware 500 tok/s", cfg: Config{PrefillTokensPerSec: 500, MaxPrefillSeconds: 40}, want: 20000},
		{name: "defaults when zero", cfg: Config{}, want: 220 * 40},
		{name: "capped at model max", cfg: Config{PrefillTokensPerSec: 1000, MaxPrefillSeconds: 100}, want: MaxSupportedNumCtx},
		{name: "floor at minimum", cfg: Config{PrefillTokensPerSec: 5, MaxPrefillSeconds: 1}, want: MinNumCtx},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PrefillNumCtx(tt.cfg); got != tt.want {
				t.Errorf("expected %d, got %d", tt.want, got)
			}
		})
	}
}

func TestEffectiveNumCtx(t *testing.T) {
	// On 8GB the RAM ceiling (32768) exceeds the throughput ceiling (8800),
	// so prefill latency is the binding constraint.
	cfg := Config{
		AvailableBytes:      8 << 30,
		ModelBytes:          qwen7bModelBytes,
		PrefillTokensPerSec: 220,
		MaxPrefillSeconds:   40,
	}
	got, err := EffectiveNumCtx(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 8800 {
		t.Errorf("expected 8800 (prefill bound), got %d", got)
	}

	if _, err := EffectiveNumCtx(Config{AvailableBytes: 4 << 30, ModelBytes: 7 << 30}); err == nil {
		t.Error("expected error when model exceeds memory")
	}
}

func TestAgentBudget(t *testing.T) {
	tests := []struct {
		name     string
		numCtx   int
		headroom int
		cfg      Config
		want     int
	}{
		{name: "explicit window", numCtx: 8800, headroom: 2048, want: 6752},
		{name: "default headroom", numCtx: 8800, headroom: 0, want: 6752},
		{name: "derived from cfg", numCtx: 0, headroom: 2048, cfg: Config{
			AvailableBytes: 8 << 30, ModelBytes: qwen7bModelBytes,
			PrefillTokensPerSec: 220, MaxPrefillSeconds: 40,
		}, want: 6752},
		{name: "small window floors at min", numCtx: 300, headroom: 0, want: MinAgentBudget},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AgentBudget(tt.numCtx, tt.headroom, tt.cfg)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected %d, got %d", tt.want, got)
			}
		})
	}
}

// TestAgentBudgetLessThanWindow ensures the budget never exceeds its window.
func TestAgentBudgetLessThanWindow(t *testing.T) {
	for _, numCtx := range []int{1024, 2048, 8192, 16384, 32768} {
		got, err := AgentBudget(numCtx, 0, Config{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got >= numCtx {
			t.Errorf("budget %d not below window %d", got, numCtx)
		}
	}
}

func TestNumCtxForConfig(t *testing.T) {
	cfgWithMem := func(memMB uint64) *config.Config {
		return &config.Config{
			LLM: config.LLMConfig{
				MemoryMB:            int(memMB),
				PrefillTokensPerSec: 220,
				MaxPrefillSeconds:   40,
			},
		}
	}

	// The undetectable-RAM branches only run on platforms where go-osstat
	// cannot report memory; on this machine TotalBytes succeeds so the derived
	// paths apply. Detect which is the case so assertions stay honest.
	_, ramErr := TotalBytes()
	undetectable := ramErr != nil

	tests := []struct {
		name        string
		cfg         *config.Config
		want        int
		onlyIfUnDet bool // case only meaningful when RAM is undetectable
	}{
		{
			name: "derive on 8GB, prefill-bound",
			cfg:  cfgWithMem(8 << 10), // 8 GiB in MB
			want: 8800,                // min(RAM 32768, prefill 8800)
		},
		{
			name: "RAM-bound when prefill above RAM ceiling",
			cfg: func() *config.Config {
				c := cfgWithMem(8 << 10)
				c.LLM.PrefillTokensPerSec = 1000 // 1000 * 40 = 40000 > 32768
				c.LLM.MaxPrefillSeconds = 40
				return c
			}(),
			want: 32768, // capped at model max / RAM ceiling
		},
		{
			name: "explicit below RAM ceiling respected",
			cfg: func() *config.Config {
				c := cfgWithMem(8 << 10)
				c.LLM.NumCtx = 4096
				return c
			}(),
			want: 4096,
		},
		{
			name: "explicit above RAM ceiling clamped",
			cfg: func() *config.Config {
				c := cfgWithMem(8 << 10)
				c.LLM.NumCtx = 40000 // above the 32768 RAM ceiling on 8GB
				return c
			}(),
			want: 32768,
		},
		{
			name: "explicit below RAM ceiling respected",
			cfg: func() *config.Config {
				c := cfgWithMem(8 << 10)
				c.LLM.NumCtx = 16384 // below the 32768 RAM ceiling
				return c
			}(),
			want: 16384,
		},
		{
			name: "undetectable RAM with explicit value trusted",
			cfg: func() *config.Config {
				c := cfgWithMem(0)
				c.LLM.NumCtx = 4096
				return c
			}(),
			want:        4096,
			onlyIfUnDet: true,
		},
		{
			name:        "undetectable RAM with no explicit floor",
			cfg:         cfgWithMem(0),
			want:        MinNumCtx,
			onlyIfUnDet: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.onlyIfUnDet && !undetectable {
				t.Skip("RAM is detectable on this platform; undetectable branch not exercised")
			}
			if got := NumCtxForConfig(tt.cfg); got != tt.want {
				t.Errorf("expected %d, got %d", tt.want, got)
			}
		})
	}
}
