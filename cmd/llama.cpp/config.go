package main

import (
	"github.com/william-dafriend/local-mcp/cmd/llama.cpp/tools/pkg"
	"github.com/william-dafriend/local-mcp/internal/pkg/request"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
	"github.com/william-dafriend/local-mcp/internal/pkg/settings"
)

const (
	NAME    = "llama.cpp"
	VERSION = "0.0.5"
)

func config() server.Config {
	client := request.Client()
	config := server.Config{
		ServerName:    NAME,
		ServerVersion: VERSION,
		Tools:         Tools(pkg.NewState(client), pkg.MetricsState(client)),
	}
	return server.WithMetrics(config, settings.MetricsPort())
}
