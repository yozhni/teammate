package mcp

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func registerPrompts(s *server.MCPServer, readyIdx *ReadyIndexer) {
	s.AddPrompt(mcp.NewPrompt("code_review",
		mcp.WithPromptDescription("Review code for issues, improvements, and best practices"),
		mcp.WithArgument("file_path",
			mcp.ArgumentDescription("Path to the file to review"),
			mcp.RequiredArgument(),
		),
	), handleCodeReviewPrompt(readyIdx))

	s.AddPrompt(mcp.NewPrompt("explain",
		mcp.WithPromptDescription("Explain what a function or file does"),
		mcp.WithArgument("file_path",
			mcp.ArgumentDescription("Path to the file"),
			mcp.RequiredArgument(),
		),
		mcp.WithArgument("function_name",
			mcp.ArgumentDescription("Function name to explain (optional, explains whole file if omitted)"),
		),
	), handleExplainPrompt(readyIdx))

	s.AddPrompt(mcp.NewPrompt("refactor",
		mcp.WithPromptDescription("Suggest refactoring for a code section"),
		mcp.WithArgument("file_path",
			mcp.ArgumentDescription("Path to the file"),
			mcp.RequiredArgument(),
		),
		mcp.WithArgument("goal",
			mcp.ArgumentDescription("Refactoring goal (e.g., 'improve readability', 'reduce complexity')"),
			mcp.RequiredArgument(),
		),
	), handleRefactorPrompt(readyIdx))
}

func handleCodeReviewPrompt(_ *ReadyIndexer) server.PromptHandlerFunc {
	return func(ctx context.Context, req mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		filePath := req.Params.Arguments["file_path"]

		promptText := fmt.Sprintf(
			"Please review the code in %s. Look for:\n"+
				"1. Bugs or potential issues\n"+
				"2. Performance problems\n"+
				"3. Security concerns\n"+
				"4. Code style improvements\n"+
				"5. Missing error handling",
			filePath,
		)

		return &mcp.GetPromptResult{
			Description: fmt.Sprintf("Code review for %s", filePath),
			Messages: []mcp.PromptMessage{
				{
					Role: mcp.RoleUser,
					Content: mcp.TextContent{
						Type: "text",
						Text: promptText,
					},
				},
			},
		}, nil
	}
}

func handleExplainPrompt(_ *ReadyIndexer) server.PromptHandlerFunc {
	return func(ctx context.Context, req mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		filePath := req.Params.Arguments["file_path"]
		funcName := req.Params.Arguments["function_name"]

		var promptText string
		if funcName != "" {
			promptText = fmt.Sprintf(
				"Explain what %s in %s does. Include:\n"+
					"1. Purpose and behavior\n"+
					"2. Parameters and return values\n"+
					"3. Dependencies and side effects\n"+
					"4. Error handling",
				funcName, filePath,
			)
		} else {
			promptText = fmt.Sprintf(
				"Explain what %s does. Include:\n"+
					"1. Overall purpose\n"+
					"2. Key functions and types\n"+
					"3. Dependencies\n"+
					"4. How it fits into the project",
				filePath,
			)
		}

		return &mcp.GetPromptResult{
			Description: fmt.Sprintf("Explanation of %s", filePath),
			Messages: []mcp.PromptMessage{
				{
					Role: mcp.RoleUser,
					Content: mcp.TextContent{
						Type: "text",
						Text: promptText,
					},
				},
			},
		}, nil
	}
}

func handleRefactorPrompt(_ *ReadyIndexer) server.PromptHandlerFunc {
	return func(ctx context.Context, req mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		filePath := req.Params.Arguments["file_path"]
		goal := req.Params.Arguments["goal"]

		promptText := fmt.Sprintf(
			"Suggest refactoring for %s with goal: %s. Consider:\n"+
				"1. Current code structure\n"+
				"2. Potential improvements\n"+
				"3. Trade-offs of each suggestion\n"+
				"4. Step-by-step implementation plan",
			filePath, goal,
		)

		return &mcp.GetPromptResult{
			Description: fmt.Sprintf("Refactoring suggestions for %s", filePath),
			Messages: []mcp.PromptMessage{
				{
					Role: mcp.RoleUser,
					Content: mcp.TextContent{
						Type: "text",
						Text: promptText,
					},
				},
			},
		}, nil
	}
}
