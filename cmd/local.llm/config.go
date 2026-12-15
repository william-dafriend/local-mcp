package main

import (
	"context"

	"github.com/william-dafriend/local-mcp/cmd/local.llm/tools/pkg"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
	"github.com/william-dafriend/local-mcp/internal/pkg/settings"
)

const (
	NAME    = "local-llm"
	VERSION = "0.0.2"
)

func config() server.Config {
	state := pkg.NewState()
	models, err := state.GetModelsWithDetails(context.Background())
	if err != nil {
		panic(err)
	}
	state = state.WithModels(models)
	port := settings.MetricsPort()
	config := server.Config{
		ServerName:    NAME,
		ServerVersion: VERSION,
		Tools:         Tools(&state),
	}
	return server.WithMetrics(config, port)
}
