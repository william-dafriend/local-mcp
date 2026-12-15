package server

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestServeRoundTrip(t *testing.T) {
	ts, err := NewToolset([]Tool{{Name: "echo", Handler: func(_ context.Context, arguments json.RawMessage) ([]Content, error) {
		return []Content{{Type: "text", Text: string(arguments)}}, nil
	}}})
	if err != nil {
		t.Fatalf("NewToolset: %v", err)
	}
	state, err := NewState(ServerInfo{Name: "test-server", Version: "0.0.0"}, "", ts)
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"nope/nope"}`,
		`not json`,
		``,
	}, "\n")

	var stdout, stderr bytes.Buffer
	if err := Serve(context.Background(), state, strings.NewReader(input), &stdout, &stderr); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	lines := strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 response lines, got %d:\n%s", len(lines), stdout.String())
	}

	var init Response
	if err := json.Unmarshal([]byte(lines[0]), &init); err != nil || init.Error != nil {
		t.Fatalf("initialize response: %v (%s)", err, lines[0])
	}
	if string(init.ID) != "1" {
		t.Fatalf("initialize id = %s", init.ID)
	}

	var list Response
	if err := json.Unmarshal([]byte(lines[1]), &list); err != nil || list.Error != nil {
		t.Fatalf("tools/list response: %v (%s)", err, lines[1])
	}

	var call Response
	if err := json.Unmarshal([]byte(lines[2]), &call); err != nil || call.Error != nil {
		t.Fatalf("tools/call response: %v (%s)", err, lines[2])
	}
	var result CallResult
	if err := json.Unmarshal(mustMarshal(t, call.Result), &result); err != nil || result.Content[0].Text != `{"text":"hi"}` {
		t.Fatalf("tools/call result: %v (%v)", err, call.Result)
	}

	var methodNotFound Response
	if err := json.Unmarshal([]byte(lines[3]), &methodNotFound); err != nil || methodNotFound.Error == nil || methodNotFound.Error.Code != ErrCodeMethodNotFound {
		t.Fatalf("expected -32601, got %s", lines[3])
	}

	var parseErr Response
	if err := json.Unmarshal([]byte(lines[4]), &parseErr); err != nil || parseErr.Error == nil || parseErr.Error.Code != ErrCodeParse {
		t.Fatalf("expected -32700, got %s", lines[4])
	}
	if string(parseErr.ID) != "null" {
		t.Fatalf("parse error id = %s", parseErr.ID)
	}
}

func TestServeStopsOnCancelledContext(t *testing.T) {
	state, err := NewState(ServerInfo{Name: "test-server"}, "", Toolset{})
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = Serve(ctx, state, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected context error")
	}
}
