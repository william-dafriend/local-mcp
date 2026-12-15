package main

import (
	"context"

	"github.com/william-dafriend/local-mcp/cmd/local.llm/tools"
	"github.com/william-dafriend/local-mcp/cmd/local.llm/tools/pkg"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

// Tools builds the server's toolset. The state pointer is the single owner of
// the model cache: the ListModels handler closure holds it for the server's
// lifetime, so repeated calls share one cache.
func Tools(s *pkg.State) []server.Tool {
	models, err := s.GetModelsWithDetails(context.Background())
	if err != nil {
		panic(err)
	}
	return []server.Tool{
		tools.ListModels(s.ListModels),
		tools.Delegate(models, s.Delegate),
	}
}
