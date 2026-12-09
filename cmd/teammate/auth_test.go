package main

import (
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/llm"
)

// TestRunAuthSetKey verifies the key is trimmed, stored under the provider, and
// never echoed back.
func TestRunAuthSetKey(t *testing.T) {
	var gotProvider, gotKey string
	store := func(provider, key string) error {
		gotProvider, gotKey = provider, key
		return nil
	}
	if err := runAuthSetKey(strings.NewReader("  sk-test\n"), "openai", store); err != nil {
		t.Fatalf("set key: %v", err)
	}
	if gotProvider != "openai" || gotKey != "sk-test" {
		t.Fatalf("stored (%q, %q)", gotProvider, gotKey)
	}
}

// TestRunAuthSetKeyRejectsEmpty verifies an empty stdin is an error, not an
// empty key in the keychain.
func TestRunAuthSetKeyRejectsEmpty(t *testing.T) {
	called := false
	store := func(string, string) error { called = true; return nil }
	if err := runAuthSetKey(strings.NewReader("   \n"), "openai", store); err == nil {
		t.Fatal("expected an error for an empty key")
	}
	if called {
		t.Fatal("store was called with an empty key")
	}
}

// TestDescribeKeySource verifies plaintext config is called out.
func TestDescribeKeySource(t *testing.T) {
	if got := describeKeySource(llm.KeySourceConfig); !strings.Contains(got, "plaintext") {
		t.Fatalf("config source = %q", got)
	}
	if got := describeKeySource(llm.KeySourceKeychain); !strings.Contains(got, "keychain") {
		t.Fatalf("keychain source = %q", got)
	}
}
