package main

import (
	"github.com/william-dafriend/local-mcp/cmd/llama.cpp/tools"
	"github.com/william-dafriend/local-mcp/cmd/llama.cpp/tools/pkg"
	"github.com/william-dafriend/local-mcp/internal/pkg/metrics"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

func Tools(state pkg.State, mState metrics.State) []server.Tool {
	return []server.Tool{
		tools.Metrics(mState),
		tools.Slots(state.Slots),
	}
}
