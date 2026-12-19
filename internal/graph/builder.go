package graph

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yozhni/teammate/internal/parser"
)

// Builder constructs graph nodes and edges from parsed source code.
type Builder struct {
	store *Store
}

// CreateBuilder creates a new Builder that persists data to the given Store.
func CreateBuilder(store *Store) *Builder {
	return &Builder{store: store}
}

// BuildFromChunks creates graph nodes for each parsed code chunk.
func (b *Builder) BuildFromChunks(chunks []parser.Chunk, filePath string, packageName string) error {
	for _, chunk := range chunks {
		node := &Node{
			Name:       chunk.Name,
			Kind:       mapChunkType(chunk.Type),
			FilePath:   filePath,
			StartLine:  chunk.StartRow + 1,
			EndLine:    chunk.EndRow + 1,
			Package:    packageName,
			IsExternal: false,
		}

		_, err := b.store.UpsertNode(node)
		if err != nil {
			return fmt.Errorf("upsert node: %w", err)
		}
	}

	return nil
}

// BuildFromReferences creates graph edges for each parsed code reference.
func (b *Builder) BuildFromReferences(refs []parser.Reference, filePath string, chunks []parser.Chunk) error {
	for _, ref := range refs {
		sourceID, err := b.resolveSourceNode(ref, filePath, chunks)
		if err != nil {
			return err
		}
		if sourceID == 0 {
			continue // unresolved source — skip this edge
		}

		targetID, err := b.resolveTargetNode(ref)
		if err != nil {
			return err
		}

		if err := b.upsertEdge(sourceID, targetID, ref, filePath); err != nil {
			return err
		}
	}

	return nil
}

func (b *Builder) resolveSourceNode(ref parser.Reference, filePath string, chunks []parser.Chunk) (int64, error) {
	chunk, found := b.findEnclosingChunk(ref, chunks)
	if !found {
		// A call outside any declaration (for example a top-level JS callback)
		// still has a source: the file/module containing it.
		return b.ensureModuleNode(filePath)
	}

	existingNodes, err := b.store.FindNodesByName(chunk.Name)
	if err != nil {
		return 0, fmt.Errorf("find source node: %w", err)
	}
	for _, n := range existingNodes {
		if n.FilePath == filePath && n.StartLine == chunk.StartRow+1 {
			return n.ID, nil
		}
	}

	// Fallback: create node from chunk position data.
	sourceNode := &Node{
		Name:       chunk.Name,
		Kind:       mapChunkType(chunk.Type),
		FilePath:   filePath,
		StartLine:  chunk.StartRow + 1,
		EndLine:    chunk.EndRow + 1,
		Package:    extractPackageFromPath(filePath),
		IsExternal: false,
	}
	sourceID, err := b.store.UpsertNode(sourceNode)
	if err != nil {
		return 0, fmt.Errorf("upsert source node: %w", err)
	}
	return sourceID, nil
}

// ensureModuleNode returns the module node that represents filePath as the
// source of call sites without an enclosing declaration.
func (b *Builder) ensureModuleNode(filePath string) (int64, error) {
	name := filepath.Base(filePath)
	existing, err := b.store.FindNodesByName(name)
	if err != nil {
		return 0, fmt.Errorf("find module node: %w", err)
	}
	for _, n := range existing {
		if n.Kind == NodeModule && n.FilePath == filePath {
			return n.ID, nil
		}
	}
	id, err := b.store.UpsertNode(&Node{
		Name:      name,
		Kind:      NodeModule,
		FilePath:  filePath,
		StartLine: 1,
		EndLine:   1,
		Package:   extractPackageFromPath(filePath),
	})
	if err != nil {
		return 0, fmt.Errorf("upsert module node: %w", err)
	}
	return id, nil
}

// findEnclosingChunk returns the chunk that contains the reference's line, or nil if none.
func (b *Builder) findEnclosingChunk(ref parser.Reference, chunks []parser.Chunk) (*parser.Chunk, bool) {
	for i := range chunks {
		if chunks[i].StartRow+1 <= ref.StartLine && ref.StartLine <= chunks[i].EndRow+1 {
			return &chunks[i], true
		}
	}
	return nil, false
}

func (b *Builder) resolveTargetNode(ref parser.Reference) (int64, error) {
	targetKind := mapRefKind(ref.Kind)

	existingTargets, err := b.store.FindNodesByName(ref.Name)
	if err != nil {
		return 0, fmt.Errorf("find target node: %w", err)
	}
	for _, n := range existingTargets {
		if n.Kind == targetKind && n.FilePath == ref.FilePath {
			return n.ID, nil
		}
	}

	// A call whose declaration is not in this file is a reference to a symbol,
	// not a definition. Storing it as NodeReference keeps call sites out of
	// definition lookups and the graph CLI definition list.
	kind := targetKind
	if ref.Kind == parser.RefCall {
		kind = NodeReference
	}

	targetNode := &Node{
		Name:       ref.Name,
		Kind:       kind,
		FilePath:   ref.FilePath,
		StartLine:  ref.StartLine,
		EndLine:    ref.EndLine,
		Package:    extractPackage(ref.Name),
		IsExternal: ref.IsExternal,
	}
	targetID, err := b.store.UpsertNode(targetNode)
	if err != nil {
		return 0, fmt.Errorf("upsert target node: %w", err)
	}
	return targetID, nil
}

func (b *Builder) upsertEdge(sourceID, targetID int64, ref parser.Reference, filePath string) error {
	edge := &Edge{
		SourceID:   sourceID,
		TargetID:   targetID,
		Kind:       mapRefEdgeKind(ref.Kind),
		FilePath:   filePath,
		LineNumber: ref.StartLine,
	}

	_, err := b.store.UpsertEdge(edge)
	if err != nil {
		return fmt.Errorf("upsert edge: %w", err)
	}
	return nil
}

// BuildFromFile populates the graph from all chunks and references in a file.
func (b *Builder) BuildFromFile(chunks []parser.Chunk, refs []parser.Reference, filePath string) error {
	packageName := extractPackageFromPath(filePath)

	err := b.BuildFromChunks(chunks, filePath, packageName)
	if err != nil {
		return fmt.Errorf("build chunks: %w", err)
	}

	err = b.BuildFromReferences(refs, filePath, chunks)
	if err != nil {
		return fmt.Errorf("build references: %w", err)
	}

	return nil
}

// GetStats returns aggregate counts of nodes, edges, and packages.
func (b *Builder) GetStats() (*Stats, error) {
	return b.store.GetStats()
}

func mapChunkType(ct parser.ChunkType) NodeKind {
	switch ct {
	case parser.ChunkFunction:
		return NodeFunction
	case parser.ChunkTypeDecl:
		return NodeType
	case parser.ChunkImport:
		return NodeImport
	case parser.ChunkConstant:
		return NodeConstant
	case parser.ChunkVariable:
		return NodeVariable
	default:
		return NodeBuiltin
	}
}

func mapRefKind(rk parser.ReferenceKind) NodeKind {
	switch rk {
	case parser.RefCall:
		return NodeFunction
	case parser.RefImport:
		return NodeImport
	case parser.RefType:
		return NodeType
	case parser.RefPackage:
		return NodePackage
	default:
		return NodeFunction
	}
}

func mapRefEdgeKind(rk parser.ReferenceKind) EdgeKind {
	switch rk {
	case parser.RefCall:
		return EdgeCalls
	case parser.RefImport:
		return EdgeImports
	case parser.RefType:
		return EdgeUses
	case parser.RefPackage:
		return EdgeUses
	default:
		return EdgeUses
	}
}

func extractPackage(name string) string {
	parts := strings.Split(name, ".")
	if len(parts) > 1 {
		return parts[0]
	}
	return ""
}

func extractPackageFromPath(filePath string) string {
	dir := filepath.Dir(filePath)
	parts := strings.Split(dir, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
}
