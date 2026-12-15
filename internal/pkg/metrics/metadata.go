package metrics

import (
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

func metadata(handler server.ToolHandler) server.Tool {
	return server.Tool{
		Name:        "metrics",
		Title:       "Metrics",
		Description: "Get metrics",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"prefix": map[string]any{
					"type":        "string",
					"description": "Only return metrics starting with this prefix, e.g. 'prefix:with'",
				},
				"limit": map[string]any{
					"type":        "integer",
					"minimum":     1,
					"maximum":     500,
					"description": "Max number of metrics to return",
				},
			},
			"required":             []string{"prefix"},
			"additionalProperties": false,
		},
		Handler: handler,
	}
}
