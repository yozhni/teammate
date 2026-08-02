package graph

import (
	"fmt"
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
