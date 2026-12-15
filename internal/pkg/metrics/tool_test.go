package metrics

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTool(t *testing.T) {
	state := State{
		Url:     "http://localhost:9090/metrics",
		Client:  &http.Client{},
		MaxSize: 1 << 20,
	}
	tool := Tool(state)
	if tool.Name != "metrics" {
		t.Fatalf("Name = %q, want metrics", tool.Name)
	}
	if tool.Handler == nil {
		t.Fatal("Handler is nil")
	}
	if want := "Get metrics"; tool.Description != want {
		t.Fatalf("Description = %q, want %q", tool.Description, want)
	}

	schema := tool.InputSchema
	if schema == nil {
		t.Fatal("InputSchema is nil")
	}
	if schema["type"] != "object" {
		t.Fatalf("type = %v, want object", schema["type"])
	}

	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatal("properties missing or not a map")
	}
	if _, ok := props["prefix"]; !ok {
		t.Fatal("prefix property missing")
	}
	if _, ok := props["limit"]; !ok {
		t.Fatal("limit property missing")
	}

	required, ok := schema["required"].([]string)
	if !ok || len(required) != 1 || required[0] != "prefix" {
		t.Fatalf("required = %v, want [prefix]", schema["required"])
	}
	if ap, ok := schema["additionalProperties"].(bool); !ok || ap {
		t.Fatalf("additionalProperties = %v, want false", schema["additionalProperties"])
	}
}

func TestToolHandler(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("# comment\nllamacpp:a 1\nother:b 2\n"))
	}))
	defer srv.Close()

	state := State{
		Url:     srv.URL,
		Client:  srv.Client(),
		MaxSize: 1 << 20,
	}
	tool := Tool(state)
	input, err := json.Marshal(params{Prefix: "llamacpp:"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	res, err := tool.Handler(context.Background(), input)
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if len(res) != 1 || res[0].Text != "llamacpp:a 1" {
		t.Fatalf("content = %v", res)
	}
}

func TestToolMaxSize(t *testing.T) {
	body := append(bytes.Repeat([]byte("x"), 1<<20), []byte("\ntail\n")...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	state := State{
		Url:     srv.URL,
		Client:  srv.Client(),
		MaxSize: 1 << 20,
	}
	tool := Tool(state)
	res, err := tool.Handler(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if len(res) != 1 || strings.Contains(res[0].Text, "tail") {
		t.Fatalf("content = %d items, want the body truncated at MaxSize", len(res))
	}
}

func TestMetadata(t *testing.T) {
	state := State{
		Url:     "http://localhost:9090/metrics",
		Client:  &http.Client{},
		MaxSize: 1 << 20,
	}
	tool := Tool(state)
	if tool.Name != "metrics" {
		t.Fatalf("Name = %q, want metrics", tool.Name)
	}
	if tool.Handler == nil {
		t.Fatal("Handler is nil")
	}
	if want := "Get metrics"; tool.Description != want {
		t.Fatalf("Description = %q, want %q", tool.Description, want)
	}
}
