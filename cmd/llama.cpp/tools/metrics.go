package tools

import (
	"github.com/william-dafriend/local-mcp/internal/pkg/metrics"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

func Metrics(state metrics.State) server.Tool {
	return metrics.Tool(state)
}
