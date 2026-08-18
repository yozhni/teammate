package graph

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Query provides read-only query methods over the code dependency graph.
type Query struct {
	store *Store
}

// CreateQuery creates a new Query backed by the given Store.
func CreateQuery(store *Store) *Query {
	return &Query{store: store}
}

// CallerResult holds a node that calls the queried node.
type CallerResult struct {
	Caller   *Node
	Edge     *Edge
	CallSite string
}

// CalleeResult holds a node that is called by the queried node.
type CalleeResult struct {
	Callee   *Node
	Edge     *Edge
	CallSite string
}

// ImplementorResult holds a node that implements a type.
type ImplementorResult struct {
	Implementor *Node
	Edge        *Edge
}

// DependencyResult holds a package dependency of the queried package.
type DependencyResult struct {
	Package    *Node
	IsExternal bool
}

// FindCallers returns all nodes that call the specified node.
func (q *Query) FindCallers(nodeID int64) ([]*CallerResult, error) {
	edges, err := q.store.FindEdgesByTarget(nodeID)
	if err != nil {
		return nil, fmt.Errorf("find edges by target: %w", err)
	}

	var results []*CallerResult
	for _, edge := range edges {
		if edge.Kind != EdgeCalls {
			continue
		}

		caller, err := q.store.GetNodeByID(edge.SourceID)
		if err != nil {
			return nil, fmt.Errorf("get caller node: %w", err)
		}

		results = append(results, &CallerResult{
			Caller:   caller,
			Edge:     edge,
			CallSite: fmt.Sprintf("%s:%d", edge.FilePath, edge.LineNumber),
		})
	}

	return results, nil
}

// FindCallees returns all nodes called by the specified node.
func (q *Query) FindCallees(nodeID int64) ([]*CalleeResult, error) {
	edges, err := q.store.FindEdgesBySource(nodeID)
	if err != nil {
		return nil, fmt.Errorf("find edges by source: %w", err)
	}

	var results []*CalleeResult
	for _, edge := range edges {
		if edge.Kind != EdgeCalls {
			continue
		}

		callee, err := q.store.GetNodeByID(edge.TargetID)
		if err != nil {
			return nil, fmt.Errorf("get callee node: %w", err)
		}

		results = append(results, &CalleeResult{
			Callee:   callee,
			Edge:     edge,
			CallSite: fmt.Sprintf("%s:%d", edge.FilePath, edge.LineNumber),
		})
	}

	return results, nil
}

// FindImplementors returns all nodes that implement the specified type.
func (q *Query) FindImplementors(typeID int64) ([]*ImplementorResult, error) {
	edges, err := q.store.FindEdgesByTarget(typeID)
	if err != nil {
		return nil, fmt.Errorf("find edges by target: %w", err)
	}

	var results []*ImplementorResult
	for _, edge := range edges {
		if edge.Kind != EdgeImplements {
			continue
		}

		implementor, err := q.store.GetNodeByID(edge.SourceID)
		if err != nil {
			return nil, fmt.Errorf("get implementor node: %w", err)
		}

		results = append(results, &ImplementorResult{
			Implementor: implementor,
			Edge:        edge,
		})
	}

	return results, nil
}

// FindImplementations returns all types implemented by the specified node.
func (q *Query) FindImplementations(typeID int64) ([]*ImplementorResult, error) {
	edges, err := q.store.FindEdgesBySource(typeID)
	if err != nil {
		return nil, fmt.Errorf("find edges by source: %w", err)
	}

	var results []*ImplementorResult
	for _, edge := range edges {
		if edge.Kind != EdgeImplements {
			continue
		}

		implementor, err := q.store.GetNodeByID(edge.TargetID)
		if err != nil {
			return nil, fmt.Errorf("get implementor node: %w", err)
		}

		results = append(results, &ImplementorResult{
			Implementor: implementor,
			Edge:        edge,
		})
	}

	return results, nil
}

// FindPackageDependencies returns all packages imported by the named package.
func (q *Query) FindPackageDependencies(packageName string) ([]*DependencyResult, error) {
	nodes, err := q.store.FindNodesByName(packageName)
	if err != nil {
		return nil, fmt.Errorf("find nodes by name: %w", err)
	}

	var results []*DependencyResult
	seen := make(map[int64]bool)

	for _, node := range nodes {
		edges, err := q.store.FindEdgesBySource(node.ID)
		if err != nil {
			return nil, fmt.Errorf("find edges by source: %w", err)
		}

		for _, edge := range edges {
			if edge.Kind != EdgeImports {
				continue
			}

			if seen[edge.TargetID] {
				continue
			}
			seen[edge.TargetID] = true

			target, err := q.store.GetNodeByID(edge.TargetID)
			if err != nil {
				return nil, fmt.Errorf("get target node: %w", err)
			}

			results = append(results, &DependencyResult{
				Package:    target,
				IsExternal: target.IsExternal,
			})
		}
	}

	return results, nil
}

// FindExternalDependencies returns only external packages imported by the named package.
func (q *Query) FindExternalDependencies(packageName string) ([]*DependencyResult, error) {
	deps, err := q.FindPackageDependencies(packageName)
	if err != nil {
		return nil, err
	}

	var external []*DependencyResult
	for _, dep := range deps {
		if dep.IsExternal {
			external = append(external, dep)
		}
	}

	return external, nil
}

// FindInternalDependencies returns only internal packages imported by the named package.
func (q *Query) FindInternalDependencies(packageName string) ([]*DependencyResult, error) {
	deps, err := q.FindPackageDependencies(packageName)
	if err != nil {
		return nil, err
	}

	var internal []*DependencyResult
	for _, dep := range deps {
		if !dep.IsExternal {
			internal = append(internal, dep)
		}
	}

	return internal, nil
}

// SearchNodes returns nodes whose names contain the query string.
func (q *Query) SearchNodes(query string) ([]*Node, error) {
	allNodes, err := q.store.FindNodesByKinds([]NodeKind{NodeFunction, NodeType})
	if err != nil {
		return nil, fmt.Errorf("find nodes: %w", err)
	}

	var results []*Node
	query = strings.ToLower(query)

	for _, node := range allNodes {
		if strings.Contains(strings.ToLower(node.Name), query) {
			results = append(results, node)
		}
	}

	return results, nil
}

// GetNodeContext returns a node together with its callers and callees.
func (q *Query) GetNodeContext(nodeID int64) (*NodeContext, error) {
	node, err := q.store.GetNodeByID(nodeID)
	if err != nil {
		return nil, fmt.Errorf("get node: %w", err)
	}

	callers, err := q.FindCallers(nodeID)
	if err != nil {
		return nil, fmt.Errorf("find callers: %w", err)
	}

	callees, err := q.FindCallees(nodeID)
	if err != nil {
		return nil, fmt.Errorf("find callees: %w", err)
	}

	return &NodeContext{
		Node:    node,
		Callers: callers,
		Callees: callees,
	}, nil
}

// NodeContext holds a node and its immediate call graph neighbors.
type NodeContext struct {
	Node    *Node
	Callers []*CallerResult
	Callees []*CalleeResult
}

// GetStats returns aggregate counts of nodes, edges, and packages.
func (q *Query) GetStats() (*Stats, error) {
	return q.store.GetStats()
}

// SignatureMismatch represents a function/type whose name changed since indexing.
type SignatureMismatch struct {
	Node      *Node
	FilePath  string
	LineStart int
	LineEnd   int
	Expected  string // name from graph (what was indexed)
	Actual    string // current first line content at stored lines
}

// FindDeadEdges returns edges whose source or target node no longer exists.
func (q *Query) FindDeadEdges() ([]*Edge, error) {
	edges, err := q.store.FindAllEdges()
	if err != nil {
		return nil, fmt.Errorf("find all edges: %w", err)
	}

	var dead []*Edge
	for _, edge := range edges {
		_, srcErr := q.store.GetNodeByID(edge.SourceID)
		_, tgtErr := q.store.GetNodeByID(edge.TargetID)
		if srcErr != nil || tgtErr != nil {
			dead = append(dead, edge)
		}
	}

	return dead, nil
}

// FindNodesWithoutTests returns function nodes that have no corresponding test function.
// The isTestFile function determines whether a file path is a test file.
func (q *Query) FindNodesWithoutTests(isTestFile func(string) bool) ([]*Node, error) {
	functions, err := q.store.FindNodesByKinds([]NodeKind{NodeFunction})
	if err != nil {
		return nil, fmt.Errorf("find function nodes: %w", err)
	}

	testNames := make(map[string]bool)
	for _, n := range functions {
		if isTestFile(n.FilePath) {
			testNames[n.Name] = true
		}
	}

	var withoutTests []*Node
	for _, fn := range functions {
		if fn.IsExternal {
			continue
		}
		if isTestFile(fn.FilePath) {
			continue
		}
		if !isTestableFunction(fn) {
			continue
		}
		if !testNames["Test"+fn.Name] {
			withoutTests = append(withoutTests, fn)
		}
	}

	return withoutTests, nil
}

// isTestableFunction returns false for functions that don't need unit tests.
func isTestableFunction(fn *Node) bool {
	// init functions are framework-level, not directly testable.
	if fn.Name == "init" {
		return false
	}
	// Built-in calls (.len, .append, .make, etc.) are not project code.
	if strings.HasPrefix(fn.Name, ".") {
		return false
	}
	return true
}

// FindSignatureMismatches reads source files and compares current content to indexed names.
// Files larger than maxFileSize are skipped.
func (q *Query) FindSignatureMismatches(maxFileSize int) ([]*SignatureMismatch, error) {
	nodes, err := q.store.FindNodesByKinds([]NodeKind{NodeFunction, NodeType})
	if err != nil {
		return nil, fmt.Errorf("find nodes: %w", err)
	}

	var mismatches []*SignatureMismatch
	for _, node := range nodes {
		if m := checkSignatureMatch(node, maxFileSize); m != nil {
			mismatches = append(mismatches, m)
		}
	}

	return mismatches, nil
}

// checkSignatureMatch reads a node's source file and checks if its name still appears on the start line.
func checkSignatureMatch(node *Node, maxFileSize int) *SignatureMismatch {
	if !isCheckableNode(node) {
		return nil
	}

	lines := readFileLines(node.FilePath, maxFileSize)
	if lines == nil {
		return nil
	}

	endLine := clampEndLine(node, len(lines))
	pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(node.Name) + `\b`)
	for i := node.StartLine - 1; i < endLine; i++ {
		if i >= 0 && i < len(lines) && pattern.MatchString(lines[i]) {
			return nil
		}
	}

	actual := ""
	if node.StartLine-1 < len(lines) {
		actual = strings.TrimSpace(lines[node.StartLine-1])
	}
	return &SignatureMismatch{
		Node:      node,
		FilePath:  node.FilePath,
		LineStart: node.StartLine,
		LineEnd:   endLine,
		Expected:  node.Name,
		Actual:    actual,
	}
}

// isCheckableNode returns false for nodes that shouldn't be signature-checked.
func isCheckableNode(node *Node) bool {
	if node.IsExternal || node.StartLine == 0 {
		return false
	}
	if node.StartLine == 1 && node.EndLine == 1 {
		return false
	}
	if node.Kind != NodeFunction {
		return false
	}
	return true
}

// readFileLines reads a file and returns its lines, or nil on error or size limit.
func readFileLines(path string, maxFileSize int) []string {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if info.Size() > int64(maxFileSize) {
		return nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return strings.Split(string(content), "\n")
}

// clampEndLine returns the clamped end line within the file bounds.
func clampEndLine(node *Node, totalLines int) int {
	endLine := node.EndLine
	if endLine > totalLines {
		endLine = totalLines
	}
	if endLine < node.StartLine {
		endLine = node.StartLine
	}
	return endLine
}
