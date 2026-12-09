package llm

import "testing"

// TestKeyLookupOrder verifies environment beats keychain beats plaintext config
// and that the source is reported so a plaintext key can be flagged.
func TestKeyLookupOrder(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		keychain string
		config   string
		wantKey  string
		wantSrc  KeySource
	}{
		{
			name:    "generic env wins",
			env:     map[string]string{"TEAMMATE_API_KEY": "generic", "OPENAI_API_KEY": "provider"},
			config:  "cfg",
			wantKey: "generic", wantSrc: KeySourceEnv,
		},
		{
			name:    "provider env",
			env:     map[string]string{"OPENAI_API_KEY": "provider"},
			config:  "cfg",
			wantKey: "provider", wantSrc: KeySourceEnv,
		},
		{
			name:     "keychain beats config",
			env:      map[string]string{},
			keychain: "from-keychain",
			config:   "cfg",
			wantKey:  "from-keychain", wantSrc: KeySourceKeychain,
		},
		{
			name:    "config last resort",
			env:     map[string]string{},
			config:  "cfg",
			wantKey: "cfg", wantSrc: KeySourceConfig,
		},
		{
			name:    "none",
			env:     map[string]string{},
			wantKey: "", wantSrc: KeySourceNone,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookup := KeyLookup{
				Getenv: func(name string) string { return tt.env[name] },
				Keychain: func(string) (string, bool) {
					return tt.keychain, tt.keychain != ""
				},
			}
			key, src := lookup.Resolve(ProviderOpenAI, tt.config, []string{"OPENAI_API_KEY"})
			if key != tt.wantKey || src != tt.wantSrc {
				t.Fatalf("got (%q, %q), want (%q, %q)", key, src, tt.wantKey, tt.wantSrc)
			}
		})
	}
}
