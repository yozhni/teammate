package agent

import (
	"strings"
	"testing"
)

// TestSystemPrompt_BehaviorCalleeAndPlanRules covers the prompt rules added
// for the CI E2E run 50488207261 failures: click-login-behavior (read the
// definition body and give an answer rather than a plan) and
// search-products-call (use graph_query callees with the bare name).
func TestSystemPrompt_BehaviorCalleeAndPlanRules(t *testing.T) {
	a := &Agent{tools: CreateDefaultTools(nil, 1<<20)}
	prompt := a.buildSystemPrompt()

	rules := []string{
		"When the question asks what a symbol does or how it behaves, call\nfind_definition, then read_file the definition body and answer from that code.\nA call site alone does not describe behavior.",
		"When the question asks which function a symbol calls, call graph_query with\naction \"callees\" and the bare function name; add \"file\" when the question names\none. Answer only from the callees result.",
		"find_references returns callers: functions that call the named symbol, not the\nfunctions the symbol calls. Never answer a \"what does X call\" question from\nfind_references; use graph_query action \"callees\" for outgoing calls.",
		"When the question names a file and asks which function in that file calls a\nsymbol, call find_references with the bare symbol name and \"file\" set to that\nfile. Answer only from that file-filtered callers result.",
		"When the question asks which file calls a symbol, answer with the file path from\nthe call site exactly as shown, not only the caller name or file basename. After\nfind_references returns callers, answer from that result; do not call graph_query\naction \"callees\" to confirm a caller question.",
		"When the question names a file and a symbol, pass that file from the question as\n\"file\" to find_definition, find_references, or graph_query. Use the file named in\nthe question, never a different file.",
		"Omit \"file\" when the question names no\nfile; never guess or invent one.",
		"Exception: if the result says the file qualifier may be wrong,\ncall find_definition again without \"file\" before answering.",
		"For a question about which function a symbol calls, call graph_query with\naction \"callees\" first, before any other tool. Do not call find_references for\noutgoing calls.",
		"Do not reply with only a plan. When you intend to use a tool, emit the <tool>\ncall in the same reply.",
	}
	for _, rule := range rules {
		if strings.Count(prompt, rule) != 1 {
			t.Fatalf("system prompt contains rule %d times, want 1:\n%s", strings.Count(prompt, rule), rule)
		}
	}
}
