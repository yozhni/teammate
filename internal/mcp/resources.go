package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func registerResources(s *server.MCPServer, readyIdx *ReadyIndexer) {
	s.AddResource(mcp.NewResource("project://info",
		"Project Information",
		mcp.WithMIMEType("application/json"),
		mcp.WithResourceDescription("Project metadata and index statistics"),
	), handleProjectInfo(readyIdx))

	s.AddResource(mcp.NewResource("project://graph",
		"Dependency Graph",
		mcp.WithMIMEType("application/json"),
		mcp.WithResourceDescription("Full dependency graph as JSON"),
	), handleProjectGraph(readyIdx))

	s.AddResourceTemplate(mcp.NewResourceTemplate(
		"project://search/{query}",
		"Search Results",
	), handleSearchResource(readyIdx))
}

func handleProjectInfo(readyIdx *ReadyIndexer) server.ResourceHandlerFunc {
	return func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		idx := readyIdx.Get()
		gq := idx.GraphQuery()
		stats, err := gq.GetStats()
		if err != nil {
			return nil, fmt.Errorf("get stats: %w", err)
		}

		info := map[string]interface{}{
			"name":      "teammate",
			"version":   "0.1.0",
			"nodeCount": stats.NodeCount,
			"edgeCount": stats.EdgeCount,
			"packages":  stats.PackageCount,
		}

		jsonBytes, err := json.MarshalIndent(info, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("marshal info: %w", err)
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      "project://info",
				MIMEType: "application/json",
				Text:     string(jsonBytes),
			},
		}, nil
	}
}

func handleProjectGraph(readyIdx *ReadyIndexer) server.ResourceHandlerFunc {
	return func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		idx := readyIdx.Get()
		gq := idx.GraphQuery()
		stats, err := gq.GetStats()
		if err != nil {
			return nil, fmt.Errorf("get stats: %w", err)
		}

		graphData := map[string]interface{}{
			"nodeCount": stats.NodeCount,
			"edgeCount": stats.EdgeCount,
			"packages":  stats.PackageCount,
		}

		jsonBytes, err := json.MarshalIndent(graphData, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("marshal graph: %w", err)
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      "project://graph",
				MIMEType: "application/json",
				Text:     string(jsonBytes),
			},
		}, nil
	}
}

func handleSearchResource(readyIdx *ReadyIndexer) server.ResourceTemplateHandlerFunc {
	return func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		idx := readyIdx.Get()
		uri := req.Params.URI

		query := strings.TrimPrefix(uri, "project://search/")
		if query == "" {
			return nil, fmt.Errorf("empty search query")
		}

		results, err := idx.Search(ctx, query, 10)
		if err != nil {
			return []mcp.ResourceContents{
				mcp.TextResourceContents{
					URI:      req.Params.URI,
					MIMEType: "application/json",
					Text:     "[]",
				},
			}, nil
		}

		var searchResults []SearchResult
		for _, r := range results {
			searchResults = append(searchResults, SearchResult{
				FilePath:  r.FilePath,
				LineStart: r.LineStart,
				LineEnd:   r.LineEnd,
				ChunkType: r.ChunkType,
				ChunkName: r.ChunkName,
				Score:     r.Score,
				Snippet:   r.Snippet,
			})
		}

		jsonBytes, err := json.MarshalIndent(searchResults, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("marshal results: %w", err)
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      req.Params.URI,
				MIMEType: "application/json",
				Text:     string(jsonBytes),
			},
		}, nil
	}
}
