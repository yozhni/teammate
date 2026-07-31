package graph

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yozhni/teammate/internal/parser"
)

type Builder struct {
	store *Store
}

func CreateBuilder(store *Store) *Builder {
	return &Builder{store: store}
}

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

func (b *Builder) BuildFromReferences(refs []parser.Reference, filePath string, chunks []parser.Chunk) error {
	for _, ref := range refs {
		sourceName := filepath.Base(filePath)
		for _, chunk := range chunks {
			if chunk.StartRow+1 <= ref.StartLine && ref.StartLine <= chunk.EndRow+1 {
				sourceName = chunk.Name
				break
			}
		}

		existingNodes, err := b.store.FindNodesByName(sourceName)
		if err != nil {
			return fmt.Errorf("find source node: %w", err)
		}
		var sourceID int64
		for _, n := range existingNodes {
			if n.Kind == NodeFunction && n.FilePath == filePath {
				sourceID = n.ID
				break
			}
		}

		if sourceID == 0 {
			sourceNode := &Node{
				Name:       sourceName,
				Kind:       NodeFunction,
				FilePath:   filePath,
				StartLine:  1,
				EndLine:    1,
				Package:    extractPackageFromPath(filePath),
				IsExternal: false,
			}
			sourceID, err = b.store.UpsertNode(sourceNode)
			if err != nil {
				return fmt.Errorf("upsert source node: %w", err)
			}
		}

		targetKind := mapRefKind(ref.Kind)

		existingTargets, err := b.store.FindNodesByName(ref.Name)
		if err != nil {
			return fmt.Errorf("find target node: %w", err)
		}
		var targetID int64
		for _, n := range existingTargets {
			if n.Kind == targetKind && n.FilePath == ref.FilePath {
				targetID = n.ID
				break
			}
		}

		if targetID == 0 {
			targetNode := &Node{
				Name:       ref.Name,
				Kind:       targetKind,
				FilePath:   ref.FilePath,
				StartLine:  ref.StartLine,
				EndLine:    ref.EndLine,
				Package:    extractPackage(ref.Name),
				IsExternal: ref.IsExternal,
			}
			targetID, err = b.store.UpsertNode(targetNode)
			if err != nil {
				return fmt.Errorf("upsert target node: %w", err)
			}
		}

		edge := &Edge{
			SourceID:   sourceID,
			TargetID:   targetID,
			Kind:       mapRefEdgeKind(ref.Kind),
			FilePath:   filePath,
			LineNumber: ref.StartLine,
		}

		_, err = b.store.UpsertEdge(edge)
		if err != nil {
			return fmt.Errorf("upsert edge: %w", err)
		}
	}

	return nil
}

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
	case parser.ChunkVariable, parser.ChunkConstant:
		return NodeFunction
	default:
		return NodeFunction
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
