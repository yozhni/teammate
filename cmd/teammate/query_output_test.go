package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPrintQueryResult(t *testing.T) {
	const answer = "The Execute method is defined in command.go."

	tests := []struct {
		name     string
		useAgent bool
		response string
		want     string
	}{
		{"agent prints the answer", true, answer, answer + "\n"},
		{"streamed answer prints only a newline", false, answer, "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := printQueryResult(&buf, tt.useAgent, tt.response); err != nil {
				t.Fatal(err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}
			if tt.useAgent && !strings.Contains(buf.String(), answer) {
				t.Errorf("agent answer missing from output %q", buf.String())
			}
		})
	}
}
