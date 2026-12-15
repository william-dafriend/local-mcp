package server

import (
	"context"
	"fmt"
	"io"
	"os"
)

// Config declares a server; it is the options object for construction.
type Config struct {
	ServerName    string
	ServerVersion string
	Instructions  string
	Tools         []Tool
	ListenerPort  int
}

func WithMetrics(config Config, port int) Config {
	c := config
	c.ListenerPort = port
	return c
}

// Server binds immutable state to I/O boundaries.
type Server struct {
	state  State
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

// New validates the config and builds a Server wired to the process stdio.
func New(cfg Config) (*Server, error) {
	if cfg.ServerName == "" {
		return nil, fmt.Errorf("server name is required")
	}
	tools, err := NewToolset(cfg.Tools)
	if err != nil {
		return nil, err
	}
	state, err := NewState(
		ServerInfo{Name: cfg.ServerName, Version: cfg.ServerVersion},
		cfg.Instructions,
		tools,
	)
	if err != nil {
		return nil, err
	}
	return &Server{state: state, stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr}, nil
}

// Serve runs until stdin closes or ctx is cancelled.
func (s *Server) Serve(ctx context.Context) error {
	return Serve(ctx, s.state, s.stdin, s.stdout, s.stderr)
}

// Run builds a server from cfg and serves it on the process stdio.
func Run(ctx context.Context, cfg Config) error {
	srv, err := New(cfg)
	if err != nil {
		return err
	}
	return srv.Serve(ctx)
}
