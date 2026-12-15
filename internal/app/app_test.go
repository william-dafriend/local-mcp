package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

func noop(_ context.Context, _ json.RawMessage) ([]server.Content, error) {
	return []server.Content{{Type: "text", Text: "ok"}}, nil
}

func validConfig() server.Config {
	return server.Config{
		ServerName:    "test-server",
		ServerVersion: "0.0.0",
		Tools:         []server.Tool{{Name: "noop", Handler: noop}},
	}
}

// cancelled returns a context that is already cancelled, so serving stops
// before touching process stdio.
func cancelled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestExitCode(t *testing.T) {
	if ExitCode(nil) != 0 {
		t.Fatal("nil error should exit 0")
	}
	if ExitCode(context.Canceled) != 0 {
		t.Fatal("cancellation should exit 0")
	}
	if ExitCode(fmt.Errorf("serve: %w", context.Canceled)) != 0 {
		t.Fatal("wrapped cancellation should exit 0")
	}
	if ExitCode(errors.New("read stdin: broken pipe")) != 1 {
		t.Fatal("io error should exit 1")
	}
	if ExitCode(&server.ProtocolError{Code: server.ErrCodeInternal, Message: "boom"}) != 1 {
		t.Fatal("protocol error should exit 1")
	}
}

func TestRunRejectsInvalidConfig(t *testing.T) {
	err := Run(cancelled(), server.Config{})
	if err == nil {
		t.Fatal("expected validation error for empty server name")
	}
}

func TestRunStopsOnCancelledContext(t *testing.T) {
	err := Run(cancelled(), validConfig())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestServeUntilCleanShutdown(t *testing.T) {
	var stderr bytes.Buffer
	if code := serveUntil(cancelled(), validConfig(), &stderr); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if stderr.String() != "" {
		t.Fatalf("stderr should be empty on clean shutdown, got %q", stderr.String())
	}
}

func TestReportExitLogsFailure(t *testing.T) {
	var stderr bytes.Buffer
	if code := reportExit(errors.New("server name is required"), &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "server name is required") {
		t.Fatalf("stderr = %q, want validation failure logged", stderr.String())
	}
}
