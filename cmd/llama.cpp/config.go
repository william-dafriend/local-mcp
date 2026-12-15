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
	port := settings.MetricsPort()
	return server.Config{
		ServerName:    NAME,
		ServerVersion: VERSION,
		Tools:         Tools(pkg.NewState(client), pkg.MetricsState(client)),
		ListenerPort:  port,
	}
}
