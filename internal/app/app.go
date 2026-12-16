// Package app is the process shell for standing up an MCP server: it adds
// signal handling, stderr logging, and exit-code mapping around the server
// package so main() reduces to a single call.
//
//	func main() {
//		os.Exit(app.Main(server.Config{
//			ServerName:    "echo",
//			ServerVersion: "0.1.0",
//			Tools: []server.Tool{{
//				Name:    "echo",
//				Handler: func(_ context.Context, arguments json.RawMessage) (server.CallResult, error) {
//					return server.TextContent(string(arguments)), nil
//				},
//			}},
//		})
//	}
package app

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/william-dafriend/local-mcp/internal/pkg/prometheus"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

// Main runs cfg as an MCP server on the process stdio until stdin closes or
// SIGINT/SIGTERM arrives, and returns the process exit code: ExitCode of the
// serving error. Failures are logged to stderr before returning. main()
// should exit with this code.
//
// os.Exit(Main(server.Config{Tools: []server.Tools}))
func Main(cfg server.Config) int {

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serveMetrics(ctx, cfg)
	return serveUntil(ctx, cfg, os.Stderr)
}

// Run builds the server from cfg and serves it on the process stdio until
// stdin closes or ctx is cancelled. It returns the serving error, which
// ExitCode maps to a process exit code. Programs with their own lifecycle
// should call Run directly instead of Main.
func Run(ctx context.Context, cfg server.Config) error {
	return server.Run(ctx, cfg)
}

// ExitCode maps a serving error to a process exit code: a clean shutdown
// (nil error, or context cancellation) is 0; any other error is 1.
func ExitCode(err error) int {
	if err == nil || errors.Is(err, context.Canceled) {
		return 0
	}
	return 1
}

func serveMetrics(ctx context.Context, cfg server.Config) {
	if cfg.ListenerPort != 0 {
		addr := prometheus.Address(cfg.ListenerPort)
		go func() {
			log.Printf("metrics: listening on %q", addr)
			if err := prometheus.Listen(ctx, addr); err != nil {
				log.Printf("metrics: listener failed: %v", err)
				return
			}
			log.Print("metrics: listener stopped")
		}()
	}
}

// serveUntil serves cfg and maps the outcome to an exit code. The stdio loop
// blocks reading stdin, which context cancellation cannot interrupt, so
// serving is raced against ctx here in the shell: on cancellation we return
// and leave the blocked reader behind, since the process exits. The server
// core stays free of I/O and concurrency.
func serveUntil(ctx context.Context, cfg server.Config, stderr io.Writer) int {
	done := make(chan error, 1)
	go func() { done <- Run(ctx, cfg) }()
	select {
	case <-ctx.Done():
		return 0
	case err := <-done:
		return reportExit(err, stderr)
	}
}

// reportExit maps a serving error to an exit code, logging failures to
// stderr before returning.
func reportExit(err error, stderr io.Writer) int {
	code := ExitCode(err)
	if code != 0 {
		log.New(stderr, "github.com/william-dafriend/local-mcp: ", log.LstdFlags).Print(err)
	}
	return code
}
