package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
)

// maxReadFileWindow caps the number of lines a single read_file call returns.
// A 200-line read is ~2.5k tokens: large enough to be useful, small enough that
// one call cannot consume the whole agent context budget.
const maxReadFileWindow = 200

// maxSuggestions caps how many near-match paths a missing-file error offers.
// More than three is noise and spends context on guesses.
const maxSuggestions = 3

// suggestionWalkLimit bounds how many entries a near-match lookup examines. A
// failed read must stay cheap even in a tree much larger than the test corpus;
// the walk stops at this many entries and keeps the matches it has.
const suggestionWalkLimit = 10000

// definitionSearchTopK bounds the code-search fallback in find_definition.
const definitionSearchTopK = 5

// definitionKindWords are the words models put around a symbol when asking
// where it is defined. They are stripped before lookup because the graph
// matches names exactly, and "struct Command" is not a name.
var definitionKindWords = map[string]bool{
	"struct": true, "type": true, "func": true, "function": true,
	"method": true, "interface": true, "variable": true, "var": true,
	"const": true, "constant": true, "definition": true, "defined": true,
	"declaration": true, "declared": true,
}

// CreateDefaultTools returns the standard set of tools available to the agent.
// find_definition comes first: definition questions are the ones the lexical
// search ranks worst, so the authoritative lookup must be the first option.
// find_references follows it: caller questions must not be answered from a
// definition lookup.
func CreateDefaultTools(searcher index.Searcher, maxFileSize int) []Tool {
	return []Tool{
		&DefinitionTool{searcher: searcher},
		&ReferenceTool{searcher: searcher},
		&SearchTool{searcher: searcher},
		&GraphQueryTool{searcher: searcher},
		&ReadFileTool{maxFileSize: maxFileSize},
	}
}

// DefinitionTool resolves a symbol to its declaration through the code graph,
// falling back to code search for symbols the parser does not model (such as
// package-level variables).
type DefinitionTool struct {
	searcher index.Searcher
	root     string
}

// SetProjectRoot sets the directory that result paths are displayed relative to.
func (t *DefinitionTool) SetProjectRoot(root string) {
	t.root = root
}

// Name returns the tool name.
func (t *DefinitionTool) Name() string { return "find_definition" }

// Description returns the tool description.
func (t *DefinitionTool) Description() string {
	return "Find the authoritative definition of a function, type, method, or variable. Args: {\"name\": \"...\", \"file\": \"...\"}. Use this first when asked which file defines a symbol; pass the bare identifier, e.g. \"Command\". The optional file qualifier selects one definition when a name is declared in multiple files."
}

// Execute runs the graph lookup and the search fallback, and returns both.
func (t *DefinitionTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var params struct {
		Name string `json:"name"`
		File string `json:"file"`
	}
	if err := decodeArgs(args, &params, []string{"name", "file"}, []string{"name"}); err != nil {
		return "", err
	}

	name := normalizeDefinitionName(params.Name)
	if name == "" {
		return "", fmt.Errorf("argument \"name\" holds only a kind word; pass the bare symbol name, e.g. \"Command\"")
	}

	exact, lookup, err := definitionNodes(t.searcher.GraphQuery(), name)
	if err != nil {
		return "", err
	}

	// An exact declaration is authoritative; a search hit cannot improve on
	// it and would only add noise. A file qualifier narrows those declarations
	// when it matches. When it does not match, report the miss with a retry
	// hint so a guessed file cannot make the model label a real symbol as not
	// defined, while still keeping explicit file-scoped output scoped.
	matched := filterNodesIfFile(exact, params.File)
	if len(matched) > 0 {
		return index.FormatDefinitionResult(name, matched, nil), nil
	}

	results, err := t.searcher.Search(ctx, lookup, definitionSearchTopK)
	if err != nil {
		return "", fmt.Errorf("search: %w", err)
	}
	if params.File != "" {
		filtered := filterResultsByFile(results, params.File)
		if len(filtered) > 0 {
			return index.FormatDefinitionResult(name, nil, filtered), nil
		}
		if len(exact) > 0 || len(results) > 0 {
			return formatDefinitionFileMiss(name, params.File), nil
		}
		results = filtered
	}
	return index.FormatDefinitionResult(name, exact, results), nil
}

// formatDefinitionFileMiss reports that a file-qualified lookup found nothing
// in that file. It deliberately does not print declarations from other files
// (the file qualifier scopes the output), but tells the agent to retry without
// "file" before concluding the symbol is not defined; the model guessed files
// in CI E2E run 51036140562 and treated the scoped miss as a nonexistent
// symbol.
func formatDefinitionFileMiss(name, file string) string {
	return fmt.Sprintf("NO EXACT DEFINITION for %q in %q.\nNo definition was found in that file. The file qualifier may be wrong; retry find_definition without \"file\" before concluding the symbol is not defined.", name, file)
}

// definitionNodes resolves exact declarations for name. A phrase such as
// "Command in cobra" has no exact node, but one of its tokens does; it retries
// token by token before returning a miss and the lookup term to use for the
// search fallback.
func definitionNodes(gq *graph.Query, name string) ([]*graph.Node, string, error) {
	exact, err := exactDefinitionNodes(gq, name)
	if err != nil {
		return nil, name, err
	}
	if len(exact) > 0 {
		return exact, name, nil
	}
	for _, token := range strings.Fields(name) {
		tokenNodes, tokenErr := exactDefinitionNodes(gq, token)
		if tokenErr != nil {
			return nil, name, tokenErr
		}
		if len(tokenNodes) > 0 {
			return tokenNodes, token, nil
		}
	}
	return nil, name, nil
}

// filterNodesIfFile applies the optional file qualifier only when set.
func filterNodesIfFile(nodes []*graph.Node, file string) []*graph.Node {
	if file == "" {
		return nodes
	}
	return filterNodesByFile(nodes, file)
}

// exactDefinitionNodes returns graph nodes whose name equals name, ignoring
// case. A nil query (a searcher without a graph) yields no nodes, so the
// search fallback still answers.
func exactDefinitionNodes(gq *graph.Query, name string) ([]*graph.Node, error) {
	if gq == nil {
		return nil, nil
	}
	nodes, err := gq.SearchNodes(name)
	if err != nil {
		return nil, fmt.Errorf("search nodes: %w", err)
	}
	return index.FilterExactNodes(nodes, name), nil
}

// normalizeDefinitionName strips backticks, quotes and kind words so that
// "struct Command", "Command struct definition" and "`Command`" all resolve to
// "Command".
func normalizeDefinitionName(raw string) string {
	trimmed := strings.TrimSpace(strings.Trim(raw, "`'\""))
	var kept []string
	for _, word := range strings.Fields(trimmed) {
		word = strings.Trim(word, "`'\".,:;?()[]")
		if word == "" || definitionKindWords[strings.ToLower(word)] {
			continue
		}
		kept = append(kept, word)
	}
	return strings.Join(kept, " ")
}

// ReferenceTool resolves the call sites of a symbol through the code graph.
// Call sites are matched by name and by the final identifier of a qualified
// call, so cmd.execute and self.get_connection resolve without a language list.
type ReferenceTool struct {
	searcher index.Searcher
}

// Name returns the tool name.
func (t *ReferenceTool) Name() string { return "find_references" }

// Description returns the tool description.
func (t *ReferenceTool) Description() string {
	return `Find the callers of a symbol: call sites that invoke it (incoming calls). Args: {"name": "...", "file": "..."}. The optional file qualifier limits callers to that file. This does not list what the symbol calls; use graph_query action "callees" for outgoing calls. Pass the bare symbol name; the query also matches qualified calls such as cmd.execute or self.get_connection.`
}

// Execute runs the shared reference query and formats its call sites.
func (t *ReferenceTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var params struct {
		Name string `json:"name"`
		File string `json:"file"`
	}
	if err := decodeArgs(args, &params, []string{"name", "file"}, []string{"name"}); err != nil {
		return "", err
	}

	name := strings.TrimSpace(strings.Trim(params.Name, "`'\""))
	if name == "" {
		return "", fmt.Errorf("argument \"name\" is empty")
	}

	gq := t.searcher.GraphQuery()
	if gq == nil {
		return "", fmt.Errorf("the code graph is not available for this index")
	}

	callers, err := gq.FindReferenceCallers(name)
	if err != nil {
		return "", fmt.Errorf("find references: %w", err)
	}
	return formatCallersWithFile(name, params.File, callers), nil
}

// SearchTool searches indexed code by natural language query.
type SearchTool struct {
	searcher index.Searcher
	root     string
}

// SetProjectRoot sets the directory that result paths are displayed relative to.
func (t *SearchTool) SetProjectRoot(root string) {
	t.root = root
}

// Name returns the tool name.
func (t *SearchTool) Name() string { return "search" }

// Description returns the tool description.
func (t *SearchTool) Description() string {
	return "Search indexed code by natural language query. Args: {\"query\": \"...\", \"top_k\": 8}"
}

// Execute runs the search and returns formatted results.
func (t *SearchTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var params struct {
		Query string `json:"query"`
		TopK  int    `json:"top_k"`
	}
	if err := decodeArgs(args, &params, []string{"query", "top_k"}, nil); err != nil {
		return "", err
	}
	if params.TopK == 0 {
		params.TopK = 5
	}
	if params.TopK > 8 {
		params.TopK = 8
	}

	results, err := t.searcher.Search(ctx, params.Query, params.TopK)
	if err != nil {
		return "", fmt.Errorf("search: %w", err)
	}

	if len(results) == 0 {
		return "No results found.", nil
	}

	var sb strings.Builder
	for i, r := range results {
		fmt.Fprintf(&sb, "%d. %s:%d-%d [%s] %s (score: %.4f)\n",
			i+1, displayPath(t.root, r.FilePath), r.LineStart, r.LineEnd, r.ChunkType, r.ChunkName, r.Score)
		if r.Snippet != "" {
			snippet := r.Snippet
			if len(snippet) > 300 {
				snippet = snippet[:300] + "..."
			}
			fmt.Fprintf(&sb, "   %s\n", snippet)
		}
	}
	return sb.String(), nil
}

// GraphQueryTool queries the code dependency graph.
type GraphQueryTool struct {
	searcher index.Searcher
}

// Name returns the tool name.
func (t *GraphQueryTool) Name() string { return "graph_query" }

// Description returns the tool description.
func (t *GraphQueryTool) Description() string {
	return "Query the code dependency graph. Args: {\"action\": \"callers|callees|implementors|dependencies\", \"name\": \"...\", \"file\": \"...\"}. action \"callers\" lists functions that call the symbol (incoming); action \"callees\" lists functions the symbol calls (outgoing). For callers, the optional file qualifier limits results to callers in that file; for callees and implementors it selects a definition declared in that file."
}

// Execute runs the graph query and returns formatted results.
func (t *GraphQueryTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var params struct {
		Action string `json:"action"`
		Name   string `json:"name"`
		File   string `json:"file"`
	}
	if err := decodeArgs(args, &params, []string{"action", "name", "file"}, []string{"action"}); err != nil {
		return "", err
	}

	gq := t.searcher.GraphQuery()
	if gq == nil {
		return "", fmt.Errorf("the code graph is not available for this index")
	}

	switch params.Action {
	case "callers":
		return executeCallers(gq, params.Name, params.File)
	case "callees":
		return executeCallees(gq, params.Name, params.File)
	case "implementors":
		return executeImplementors(gq, params.Name, params.File)
	case "dependencies":
		return executeDependencies(gq, params.Name, params.File)
	default:
		return "", fmt.Errorf("unknown action: %s (use callers, callees, implementors, or dependencies)", params.Action)
	}
}

func executeCallers(gq *graph.Query, name, file string) (string, error) {
	// Callers use the shared reference query: it resolves exact and qualified
	// targets, aggregates their edges and deduplicates call sites.
	results, err := gq.FindReferenceCallers(name)
	if err != nil {
		return "", fmt.Errorf("find callers: %w", err)
	}
	return formatCallersWithFile(name, file, results), nil
}

// formatCallersWithFile filters callers to file. When the qualifier has no
// match but the symbol has callers elsewhere, it reports those callers with a
// note instead of a false "no callers" result, so a guessed file or directory
// qualifier cannot hide a real call site. When the qualifier does match, only
// matching callers are shown.
func formatCallersWithFile(name, file string, callers []*graph.CallerResult) string {
	if file == "" {
		return formatCallersForAgent(name, callers)
	}
	filtered := filterCallersByFile(callers, file)
	if len(filtered) > 0 || len(callers) == 0 {
		return formatCallersForAgent(name, filtered)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "No callers of %q in %q. Callers outside that file:\n", name, file)
	sb.WriteString(formatCallersForAgent(name, callers))
	return sb.String()
}

// formatCallersForAgent adds the caller/callee direction reminder to caller
// output for the model. The shared formatter stays user-facing and unchanged;
// the reminder names the tool and action for outgoing calls.
func formatCallersForAgent(name string, callers []*graph.CallerResult) string {
	return index.FormatReferences(name, callers) + "These are incoming callers only; for functions this symbol calls, call graph_query action \"callees\".\n"
}

// filterCallersByFile keeps the callers whose declaring file matches file.
// The file qualifier scopes a callers question such as "which function in
// core/sync.py calls get_connection" without changing the target lookup.
func filterCallersByFile(results []*graph.CallerResult, file string) []*graph.CallerResult {
	filtered := make([]*graph.CallerResult, 0, len(results))
	for _, result := range results {
		if result.Caller != nil && nodeMatchesFile(result.Caller, file) {
			filtered = append(filtered, result)
		}
	}
	return filtered
}

func executeCallees(gq *graph.Query, name, file string) (string, error) {
	nodes, err := resolveGraphNodes(gq, name, file)
	if err != nil {
		return "", fmt.Errorf("search nodes: %w", err)
	}
	if len(nodes) == 0 {
		return noNodesMessage(name, file), nil
	}
	return formatCalleeNodes(gq, nodes)
}

func executeImplementors(gq *graph.Query, name, file string) (string, error) {
	nodes, err := resolveGraphNodes(gq, name, file)
	if err != nil {
		return "", fmt.Errorf("search nodes: %w", err)
	}
	if len(nodes) == 0 {
		return noNodesMessage(name, file), nil
	}
	return formatImplementorNodes(gq, nodes)
}

func executeDependencies(gq *graph.Query, name, file string) (string, error) {
	if file != "" {
		return "", fmt.Errorf("argument \"file\" is not supported for action %q", "dependencies")
	}
	nodes, err := resolveGraphNodes(gq, name, "")
	if err != nil {
		return "", fmt.Errorf("search nodes: %w", err)
	}
	if len(nodes) == 0 {
		return noNodesMessage(name, ""), nil
	}
	results, err := gq.FindPackageDependencies(nodes[0].Name)
	if err != nil {
		return "", fmt.Errorf("find dependencies: %w", err)
	}
	return formatDependencyResults(results), nil
}

// resolveGraphNodes returns nodes matching name, preferring exact-name matches
// over substring hits, and optionally restricts them to one file. Returning
// every match prevents a duplicate name from silently answering as its first
// substring hit.
func resolveGraphNodes(gq *graph.Query, name, file string) ([]*graph.Node, error) {
	nodes, err := gq.SearchNodes(name)
	if err != nil {
		return nil, err
	}
	if exact := index.FilterExactNodes(nodes, name); len(exact) > 0 {
		nodes = exact
	}
	if file == "" {
		return nodes, nil
	}
	return filterNodesByFile(nodes, file), nil
}

// filterNodesByFile keeps the nodes whose declaring file matches file.
func filterNodesByFile(nodes []*graph.Node, file string) []*graph.Node {
	matched := make([]*graph.Node, 0, len(nodes))
	for _, node := range nodes {
		if nodeMatchesFile(node, file) {
			matched = append(matched, node)
		}
	}
	return matched
}

// filterResultsByFile keeps search results whose file matches file.
func filterResultsByFile(results []index.Result, file string) []index.Result {
	matched := make([]index.Result, 0, len(results))
	for _, result := range results {
		if pathMatchesFile(result.FilePath, file) {
			matched = append(matched, result)
		}
	}
	return matched
}

func nodeMatchesFile(node *graph.Node, file string) bool {
	return pathMatchesFile(node.FilePath, file)
}

func pathMatchesFile(got, file string) bool {
	want := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(file)), "./")
	got = strings.TrimPrefix(filepath.ToSlash(filepath.Clean(got)), "./")
	if got == want {
		return true
	}
	return strings.HasSuffix(got, "/"+want) || strings.HasSuffix(want, "/"+got)
}

func noNodesMessage(name, file string) string {
	if file != "" {
		return fmt.Sprintf("No nodes found matching %q in file %q.", name, file)
	}
	return fmt.Sprintf("No nodes found matching %q.", name)
}

// formatGraphNodeHeading names the node and its resolved file. The file is
// always shown, even for one match, so a wrong file qualifier is visible in
// the tool result rather than silently answering from another definition.
func formatGraphNodeHeading(label string, node *graph.Node) string {
	if node.FilePath != "" {
		return fmt.Sprintf("%s %s in %s:%d:\n", label, node.Name, node.FilePath, node.StartLine)
	}
	return fmt.Sprintf("%s %s:\n", label, node.Name)
}

func formatCalleeNodes(gq *graph.Query, nodes []*graph.Node) (string, error) {
	var sb strings.Builder
	for _, node := range nodes {
		results, err := gq.FindCallees(node.ID)
		if err != nil {
			return "", fmt.Errorf("find callees: %w", err)
		}
		sb.WriteString(formatGraphNodeHeading("Callees of", node))
		if len(results) == 0 {
			if len(nodes) > 1 {
				sb.WriteString("- (none)\n")
			} else {
				sb.WriteString("No callees found.\n")
			}
			continue
		}
		for _, r := range results {
			fmt.Fprintf(&sb, "- %s at %s\n", r.Callee.Name, r.CallSite)
		}
	}
	return sb.String(), nil
}

func formatImplementorNodes(gq *graph.Query, nodes []*graph.Node) (string, error) {
	var sb strings.Builder
	for _, node := range nodes {
		results, err := gq.FindImplementors(node.ID)
		if err != nil {
			return "", fmt.Errorf("find implementors: %w", err)
		}
		sb.WriteString(formatGraphNodeHeading("Implementors of", node))
		if len(results) == 0 {
			if len(nodes) > 1 {
				sb.WriteString("- (none)\n")
			} else {
				sb.WriteString("No implementors found.\n")
			}
			continue
		}
		for _, r := range results {
			fmt.Fprintf(&sb, "- %s implements target %d\n", r.Implementor.Name, r.Edge.TargetID)
		}
	}
	return sb.String(), nil
}

func formatDependencyResults(results []*graph.DependencyResult) string {
	if len(results) == 0 {
		return "No dependencies found."
	}
	var sb strings.Builder
	for _, r := range results {
		external := ""
		if r.IsExternal {
			external = " (external)"
		}
		fmt.Fprintf(&sb, "- %s%s\n", r.Package.Name, external)
	}
	return sb.String()
}

// ReadFileTool reads file content at a given path.
type ReadFileTool struct {
	maxFileSize int
	root        string
}

// SetProjectRoot sets the directory that relative paths resolve against.
func (t *ReadFileTool) SetProjectRoot(root string) {
	t.root = root
}

// Name returns the tool name.
func (t *ReadFileTool) Name() string { return "read_file" }

// Description returns the tool description.
func (t *ReadFileTool) Description() string {
	return "Read file content. Args: {\"path\": \"...\", \"start_line\": 1, \"end_line\": 50}"
}

// resolvePath maps a path sent by the model to a path relative to the project
// root. Absolute paths are accepted only when they lie inside the root. Both
// sides are canonicalised first, because a temp directory can be reached as
// /tmp/... while the process root is /private/tmp/... (macOS) or through any
// other symlink; without this, an absolute graph path is wrongly called
// outside the project.
func (t *ReadFileTool) resolvePath(p string) (string, error) {
	if filepath.IsAbs(p) {
		if t.root == "" {
			return "", fmt.Errorf("absolute paths not allowed; use a path relative to the project root")
		}
		rel, err := filepath.Rel(canonicalPath(t.root), canonicalPath(p))
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("path is outside the project; use a path relative to the project root")
		}
		p = rel
	}
	return validateAgentPath(p)
}

// canonicalPath resolves symlinks when the path exists and falls back to the
// nearest existing ancestor otherwise. It is used only for containment checks,
// never for opening the file, so the caller keeps the project-relative path.
func canonicalPath(p string) string {
	clean := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return resolved
	}
	cur := clean
	var rest []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		rest = append([]string{filepath.Base(cur)}, rest...)
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(append([]string{resolved}, rest...)...)
		}
	}
}

// displayPath shows a result path relative to root when it lies inside it,
// so the model copies relative paths into later tool calls.
func displayPath(root, path string) string {
	if root == "" || !filepath.IsAbs(path) {
		return path
	}
	rel, err := filepath.Rel(canonicalPath(root), canonicalPath(path))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return rel
}

// Execute reads the file and returns the content.
func (t *ReadFileTool) Execute(_ context.Context, args json.RawMessage) (string, error) {
	var params struct {
		Path      string `json:"path"`
		StartLine int    `json:"start_line"`
		EndLine   int    `json:"end_line"`
	}
	if err := decodeArgs(args, &params, []string{"path", "start_line", "end_line"}, []string{"path"}); err != nil {
		return "", err
	}

	cleaned, err := t.resolvePath(params.Path)
	if err != nil {
		return "", err
	}
	full := cleaned
	if t.root != "" {
		full = filepath.Join(t.root, cleaned)
	}

	if err := t.checkFileSize(full, cleaned); err != nil {
		return "", err
	}

	if params.StartLine == 0 {
		params.StartLine = 1
	}

	content, err := os.ReadFile(full)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", cleaned, pathErrorCause(err))
	}

	lines := strings.Split(string(content), "\n")
	if params.EndLine == 0 || params.EndLine > len(lines) {
		params.EndLine = len(lines)
	}
	if params.StartLine > len(lines) {
		return "", fmt.Errorf("start_line %d exceeds file length %d", params.StartLine, len(lines))
	}
	if params.EndLine-params.StartLine > maxReadFileWindow {
		params.EndLine = params.StartLine + maxReadFileWindow
	}

	selected := lines[params.StartLine-1 : params.EndLine]
	var sb strings.Builder
	for i, line := range selected {
		fmt.Fprintf(&sb, "%d: %s\n", params.StartLine+i, line)
	}
	return sb.String(), nil
}

// validateAgentPath cleans the path and rejects absolute paths and ".." components.
func validateAgentPath(path string) (string, error) {
	if filepath.IsAbs(path) {
		return "", fmt.Errorf("absolute paths not allowed")
	}
	cleaned := filepath.Clean(path)
	if strings.Contains(cleaned, "..") {
		return "", fmt.Errorf("path contains '..'")
	}
	if strings.ContainsAny(cleaned, "*?[") {
		return "", fmt.Errorf("path contains a git glob character")
	}
	if strings.HasPrefix(cleaned, ":") {
		return "", fmt.Errorf("path starts with a git pathspec prefix")
	}
	return cleaned, nil
}

// checkFileSize rejects files larger than the configured maximum. display is
// the project-relative path shown to the model, so errors never leak the root.
// A missing file is reported with near-match suggestions, so an invented path
// costs one step instead of a blind retry.
func (t *ReadFileTool) checkFileSize(path, display string) error {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return t.missingFileError(display)
		}
		return fmt.Errorf("cannot read %s: %w", display, pathErrorCause(err))
	}
	if t.maxFileSize > 0 && info.Size() > int64(t.maxFileSize) {
		return fmt.Errorf("file %s is too large (max %d bytes)", display, t.maxFileSize)
	}
	return nil
}

// missingFileError names the project-relative path that could not be read and,
// when similar files exist, up to maxSuggestions of them. Suggestions let the
// model correct an invented path instead of guessing another one.
func (t *ReadFileTool) missingFileError(display string) error {
	suggestions := t.suggestPaths(display)
	if len(suggestions) == 0 {
		return fmt.Errorf("cannot read %s: no such file or directory", display)
	}
	return fmt.Errorf("cannot read %s: no such file or directory; closest existing paths: %s",
		display, strings.Join(suggestions, ", "))
}

// metadataDirs are directories whose contents are not project source, so the
// near-match lookup skips them and stays cheap.
var metadataDirs = map[string]bool{
	".git":      true,
	".hg":       true,
	".svn":      true,
	".teammate": true,
}

// pathMatch is one near-match candidate for a missing read path, with the
// score used to rank it (lower is better).
type pathMatch struct {
	path  string
	score int
}

// suggestPaths returns up to maxSuggestions project-relative paths that are
// plausible corrections for missing. A candidate matches when its base name is
// the requested base name (case-insensitive), when either path is a suffix of
// the other, or when the base names are within two edits. The walk is bounded
// and skips VCS and agent metadata directories.
func (t *ReadFileTool) suggestPaths(missing string) []string {
	if t.root == "" {
		return nil
	}

	missing = filepath.ToSlash(filepath.Clean(missing))
	missingBase := filepath.Base(missing)

	var matches []pathMatch
	walkErr := walkProjectFiles(t.root, func(rel string) {
		if score, ok := pathMatchScore(rel, missing, missingBase); ok {
			matches = append(matches, pathMatch{path: rel, score: score})
		}
	})
	if walkErr != nil && len(matches) == 0 {
		// The root itself could not be walked; there is nothing to suggest.
		return nil
	}
	return rankSuggestions(matches)
}

// walkProjectFiles calls visit with every regular file under root, relative to
// root, skipping metadata directories and stopping after suggestionWalkLimit
// entries so a failed read stays cheap in a large tree.
func walkProjectFiles(root string, visit func(rel string)) error {
	visited := 0
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// An unreadable entry cannot produce a suggestion; skip it and
			// keep looking rather than failing the whole lookup.
			return nil
		}
		if d.IsDir() {
			if path != root && metadataDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if visited >= suggestionWalkLimit {
			return fs.SkipAll
		}
		visited++

		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		visit(filepath.ToSlash(rel))
		return nil
	})
}

// rankSuggestions orders matches by score, then by path length, and keeps at
// most maxSuggestions of them.
func rankSuggestions(matches []pathMatch) []string {
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score < matches[j].score
		}
		if len(matches[i].path) != len(matches[j].path) {
			return len(matches[i].path) < len(matches[j].path)
		}
		return matches[i].path < matches[j].path
	})

	limit := min(len(matches), maxSuggestions)
	out := make([]string, 0, limit)
	for _, match := range matches[:limit] {
		out = append(out, match.path)
	}
	return out
}

// pathMatchScore scores how well rel, an existing path, matches missing. Lower
// is better; ok is false when the paths are unrelated.
func pathMatchScore(rel, missing, missingBase string) (int, bool) {
	relBase := filepath.Base(rel)
	if strings.EqualFold(relBase, missingBase) {
		return 0, true
	}
	if strings.HasSuffix(missing, "/"+rel) || strings.HasSuffix(rel, "/"+missing) {
		return 1, true
	}
	distance := editDistance(strings.ToLower(relBase), strings.ToLower(missingBase))
	if distance <= 2 {
		return 2 + distance, true
	}
	return 0, false
}

// editDistance returns the Levenshtein distance between two file base names.
// The inputs are short, so the quadratic table costs nothing measurable.
func editDistance(a, b string) int {
	if a == b {
		return 0
	}
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}

	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// pathErrorCause returns the cause of a filesystem error without the absolute
// path, so tool errors stay relative to the project root.
func pathErrorCause(err error) error {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}
