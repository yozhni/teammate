package index

import (
	"fmt"
	"strings"

	"github.com/yozhni/teammate/internal/graph"
)

// FormatSearchResults formats search results as a numbered list.
func FormatSearchResults(results []Result) string {
	if len(results) == 0 {
		return ""
	}
	var sb strings.Builder
	for i, r := range results {
		fmt.Fprintf(&sb, "%d. %s:%d-%d [%s] %s (score: %.4f)\n",
			i+1, r.FilePath, r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName, r.Score)
		if r.Snippet != "" {
			snippet := r.Snippet
			if len(snippet) > 500 {
				snippet = snippet[:500] + "..."
			}
			fmt.Fprintf(&sb, "   %s\n", snippet)
		}
	}
	return sb.String()
}

// FormatGraphDefinitions formats graph node definitions as a list.
func FormatGraphDefinitions(nodes []*graph.Node) string {
	if len(nodes) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("Graph definitions:\n")
	for _, n := range nodes {
		fmt.Fprintf(&sb, "- %s [%s] %s:%d-%d\n", n.Name, n.Kind, n.FilePath, n.StartLine, n.EndLine)
	}
	if len(nodes) > 1 {
		sb.WriteString("Multiple definitions found. Pass \"file\" to select one.\n")
	}
	return sb.String()
}

// FormatCodeReferences formats search results as code references.
func FormatCodeReferences(results []Result) string {
	if len(results) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("Code search results:\n")
	for _, r := range results {
		fmt.Fprintf(&sb, "- %s:%d-%d [%s] %s\n", r.FilePath, r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName)
	}
	return sb.String()
}

// FilterExactNodes filters nodes to exact name match (case-insensitive).
func FilterExactNodes(nodes []*graph.Node, name string) []*graph.Node {
	var exact []*graph.Node
	for _, n := range nodes {
		if strings.EqualFold(n.Name, name) {
			exact = append(exact, n)
		}
	}
	return exact
}

// CollectCallees gathers callees for all given nodes.
func CollectCallees(gq *graph.Query, nodes []*graph.Node) []*graph.CalleeResult {
	var callees []*graph.CalleeResult
	for _, n := range nodes {
		nodeCallees, err := gq.FindCallees(n.ID)
		if err != nil {
			continue
		}
		callees = append(callees, nodeCallees...)
	}
	return callees
}

// FormatCallersList formats callers with indentation.
func FormatCallersList(callers []*graph.CallerResult) string {
	var sb strings.Builder
	sb.WriteString("Callers:\n")
	if len(callers) == 0 {
		sb.WriteString("  (none)\n")
	}
	for _, c := range callers {
		fmt.Fprintf(&sb, "  - %s at %s\n", c.Caller.Name, c.CallSite)
	}
	return sb.String()
}

// FormatCalleesList formats callees with indentation.
func FormatCalleesList(callees []*graph.CalleeResult) string {
	var sb strings.Builder
	sb.WriteString("Callees:\n")
	if len(callees) == 0 {
		sb.WriteString("  (none)\n")
	}
	for _, c := range callees {
		fmt.Fprintf(&sb, "  - %s at %s\n", c.Callee.Name, c.CallSite)
	}
	return sb.String()
}

// FormatNodeContext formats a node with its callers and callees.
func FormatNodeContext(nc *graph.NodeContext) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "=== %s (%s:%d) ===\n", nc.Node.Name, nc.Node.FilePath, nc.Node.StartLine)
	sb.WriteString(FormatCallersList(nc.Callers))
	sb.WriteString(FormatCalleesList(nc.Callees))
	sb.WriteString("\n")
	return sb.String()
}

// declarationChunkTypes reports whether a chunk type declares a symbol.
var declarationChunkTypes = map[string]bool{
	"function": true,
	"type":     true,
	"variable": true,
	"constant": true,
}

// FormatDefinitionResult renders a definition lookup honestly. An exact graph
// node or an exact-name search declaration is authoritative; other search hits
// are candidates only and are labelled as such. A true miss carries the
// NO EXACT DEFINITION header so the agent cannot present a near name as the
// definition.
func FormatDefinitionResult(name string, exact []*graph.Node, results []Result) string {
	declared := exactSearchDeclarations(name, exact, results)

	if len(exact) > 0 || len(declared) > 0 {
		var sb strings.Builder
		sb.WriteString(FormatGraphDefinitions(exact))
		if len(declared) > 0 {
			sb.WriteString("Search definitions:\n")
			sb.WriteString(FormatSearchResults(declared))
		}
		return sb.String()
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "NO EXACT DEFINITION for %q.\n", name)
	if len(results) == 0 {
		sb.WriteString("No matching symbols in the index.")
		return sb.String()
	}
	sb.WriteString("No exact declaration is in the index.")
	return sb.String()
}

// exactSearchDeclarations returns the search results that declare name exactly
// and are not already shown as an exact graph node.
func exactSearchDeclarations(name string, exact []*graph.Node, results []Result) []Result {
	var declared []Result
	for _, r := range results {
		if !strings.EqualFold(r.ChunkName, name) {
			continue
		}
		if !declarationChunkTypes[r.ChunkType] {
			continue
		}
		if matchesGraphNode(r, exact) {
			continue
		}
		declared = append(declared, r)
	}
	return declared
}

// matchesGraphNode reports whether a search result points at one of the exact
// graph nodes. Search and graph paths can be absolute or relative, so the
// comparison accepts either form ending at a path separator.
func matchesGraphNode(r Result, nodes []*graph.Node) bool {
	for _, n := range nodes {
		if n.StartLine != r.LineStart {
			continue
		}
		if n.FilePath == r.FilePath {
			return true
		}
		if pathSuffixMatch(n.FilePath, r.FilePath) || pathSuffixMatch(r.FilePath, n.FilePath) {
			return true
		}
	}
	return false
}

// pathSuffixMatch reports whether child is a path-separated suffix of parent.
// Both slash styles are accepted so a Windows index and a slash-normalised
// search result still compare equal.
func pathSuffixMatch(parent, child string) bool {
	for _, sep := range []string{"/", "\\"} {
		if strings.HasSuffix(parent, sep+child) {
			return true
		}
	}
	return false
}

// FormatReferences renders the call sites of a symbol. The output is explicitly
// name-based because the graph does not resolve types.
func FormatReferences(name string, callers []*graph.CallerResult) string {
	if len(callers) == 0 {
		return fmt.Sprintf("No call references found for %q in the index. The index may not model this language's calls; use search and read_file to confirm before saying the call does not exist.\n", name)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "References for %q (name-based):\n", name)
	seen := make(map[string]bool)
	var names []string
	for _, c := range callers {
		caller := referenceCallerName(c)
		fmt.Fprintf(&sb, "- `%s` at %s\n", caller, c.CallSite)
		if !seen[caller] {
			seen[caller] = true
			names = append(names, "`"+caller+"`")
		}
	}
	fmt.Fprintf(&sb, "Callers: %s (%d call %s).\n", strings.Join(names, ", "), len(callers), pluralWord(len(callers), "site", "sites"))
	return sb.String()
}

// referenceCallerName returns the display name for a caller. A top-level call
// has no enclosing function, so its caller node is a module named after the
// file's basename; show the full file path instead so a file-path question
// cannot be answered with an ambiguous basename such as login.js.
func referenceCallerName(c *graph.CallerResult) string {
	if c == nil || c.Caller == nil {
		return ""
	}
	if c.Caller.Kind == graph.NodeModule && c.Caller.FilePath != "" {
		return c.Caller.FilePath
	}
	return c.Caller.Name
}

// pluralWord picks the singular or plural noun for n.
func pluralWord(n int, singular, pluralForm string) string {
	if n == 1 {
		return singular
	}
	return pluralForm
}
