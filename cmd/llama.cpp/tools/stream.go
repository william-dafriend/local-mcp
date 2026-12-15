package tools

import "github.com/william-dafriend/local-mcp/internal/pkg/server"

// /models/sse
func Stream(handler server.ToolHandler) server.Tool {
	return server.Tool{
		Name:        "stream",
		Title:       "Stream",
		Description: "",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type":        "string",
					"description": "",
				},
			},
		},
		Handler: handler,
	}
}
