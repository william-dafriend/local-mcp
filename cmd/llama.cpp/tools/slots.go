package tools

import (
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

func Slots(handler server.ToolHandler) server.Tool {
	return server.Tool{
		Name:        "slots",
		Title:       "Slots",
		Description: "",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"fail_on_no_slot": map[string]any{
					"type":        "boolean",
					"description": "Respond with 503 instead of an empty slot list when no slot is free",
				},
			},
			"additionalProperties": false,
		},
		Handler: handler,
	}
}
