package main

import (
	"github.com/william-dafriend/local-mcp/cmd/local.llm/tools"
	"github.com/william-dafriend/local-mcp/cmd/local.llm/tools/pkg"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

func Tools(models []pkg.Model, s pkg.State) []server.Tool {
	return []server.Tool{
		tools.ListModels(s.ListModels),
		tools.Delegate(nil, s.Delegate),
	}
}
