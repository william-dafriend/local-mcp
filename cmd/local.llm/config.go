package main

import (
	"github.com/william-dafriend/local-mcp/cmd/local.llm/tools/pkg"
	"github.com/william-dafriend/local-mcp/internal/pkg/request"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
	"github.com/william-dafriend/local-mcp/internal/pkg/settings"
)

const (
	NAME    = "local-llm"
	VERSION = "0.0.2"
)

func config() server.Config {
	state := pkg.NewState(request.Client())
	config := server.Config{
		ServerName:    NAME,
		ServerVersion: VERSION,
		Tools:         Tools(&state),
	}
	return server.WithMetrics(config, settings.MetricsPort())
}
