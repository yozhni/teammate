package mcp

import (
	"github.com/mark3labs/mcp-go/server"
	"github.com/yozhni/teammate/internal/parser"
)

func registerTools(s *server.MCPServer, readyIdx *ReadyIndexer, p parser.Parser, maxFileSize int) {
	s.AddTool(searchTool(), handleSearch(readyIdx))
	s.AddTool(findDefinitionTool(), handleFindDefinition(readyIdx))
	s.AddTool(findReferencesTool(), handleFindReferences(readyIdx))
	s.AddTool(searchNodesTool(), handleSearchNodes(readyIdx))

	s.AddTool(readFileTool(), handleReadFile(readyIdx, maxFileSize))
	s.AddTool(listFilesTool(), handleListFiles(readyIdx))
	s.AddTool(getStructureTool(), handleGetStructure(readyIdx, p))

	s.AddTool(getCallersTool(), handleGetCallers(readyIdx))
	s.AddTool(getCalleesTool(), handleCallees(readyIdx))
	s.AddTool(getImplementorsTool(), handleImplementors(readyIdx))
	s.AddTool(getDependenciesTool(), handleDependencies(readyIdx))
	s.AddTool(getNodeContextTool(), handleNodeContext(readyIdx))

	s.AddTool(statusTool(), handleStatus(readyIdx))
}
