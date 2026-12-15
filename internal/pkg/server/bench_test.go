package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func benchState() State {
	ts, err := NewToolset([]Tool{{Name: "echo", Handler: func(_ context.Context, arguments json.RawMessage) ([]Content, error) {
		return []Content{{Type: "text", Text: string(arguments)}}, nil
	}}})
	if err != nil {
		panic(err)
	}
	state, err := NewState(ServerInfo{Name: "bench-server", Version: "0.0.0"}, "", ts)
	if err != nil {
		panic(err)
	}
	return state
}

func BenchmarkDispatchInitialize(b *testing.B) {
	state := benchState()
	req := request(json.RawMessage(`1`), methodInitialize, `{"protocolVersion":"2025-11-25"}`)
	ctx := context.Background()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Dispatch(ctx, state, req); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDispatchToolsList(b *testing.B) {
	state := benchState().WithInitialized()
	req := request(json.RawMessage(`2`), methodToolsList, "")
	ctx := context.Background()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Dispatch(ctx, state, req); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDispatchToolsCall(b *testing.B) {
	state := benchState().WithInitialized()
	req := request(json.RawMessage(`3`), methodToolsCall, `{"name":"echo","arguments":{"text":"benchmark"}}`)
	ctx := context.Background()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Dispatch(ctx, state, req); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkStdioRoundTrip(b *testing.B) {
	ts, err := NewToolset([]Tool{{Name: "echo", Handler: func(_ context.Context, arguments json.RawMessage) ([]Content, error) {
		return []Content{{Type: "text", Text: string(arguments)}}, nil
	}}})
	if err != nil {
		b.Fatalf("NewToolset: %v", err)
	}
	state, err := NewState(ServerInfo{Name: "bench-server", Version: "0.0.0"}, "", ts)
	if err != nil {
		b.Fatalf("NewState: %v", err)
	}
	ctx := context.Background()
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"text":"benchmark"}}}`,
		"",
	}, "\n")
	b.ResetTimer()
	for b.Loop() {
		if err := Serve(ctx, state, strings.NewReader(input), newDiscard(), newDiscard()); err != nil {
			b.Fatal(err)
		}
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

func newDiscard() discard { return discard{} }
