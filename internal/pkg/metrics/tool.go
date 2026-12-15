package metrics

import (
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

func Tool(s State) server.Tool {
	return metadata(s.Get)
}
