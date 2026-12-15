package tools

import (
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

// ListModels defines the list_models tool: the models the local mesh
// serves right now, with the aliases ask_local accepts.
func ListModels(handler server.ToolHandler) server.Tool {
	return server.Tool{
		Name:        "list_models",
		Title:       "List Local Models",
		Description: "List the models the local mesh serves right now, with their aliases.",
		InputSchema: map[string]any{
			"type":                 "object",
			"properties":           map[string]any{},
			"additionalProperties": false,
		},
		Handler: handler,
	}
}
