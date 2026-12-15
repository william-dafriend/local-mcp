package server

import (
	"context"
	"encoding/json"
	"testing"
)

func noop(_ context.Context, _ json.RawMessage) ([]Content, error) {
	return []Content{{Type: "text", Text: "ok"}}, nil
}

func TestNewToolsetRejectsInvalidTools(t *testing.T) {
	if _, err := NewToolset([]Tool{{Handler: noop}}); err == nil {
		t.Fatal("expected error for empty tool name")
	}
	if _, err := NewToolset([]Tool{{Name: "a"}}); err == nil {
		t.Fatal("expected error for missing handler")
	}
	if _, err := NewToolset([]Tool{{Name: "a", Handler: noop}, {Name: "a", Handler: noop}}); err == nil {
		t.Fatal("expected error for duplicate tool name")
	}
}

func TestNewToolsetDefaultsInputSchema(t *testing.T) {
	ts, err := NewToolset([]Tool{{Name: "a", Handler: noop}})
	if err != nil {
		t.Fatalf("NewToolset: %v", err)
	}
	tool, ok := ts.Lookup("a")
	if !ok {
		t.Fatal("tool not found")
	}
	if tool.InputSchema["type"] != "object" {
		t.Fatalf("inputSchema type = %v", tool.InputSchema["type"])
	}
}

func TestToolsetListSorted(t *testing.T) {
	ts, err := NewToolset([]Tool{
		{Name: "zeta", Handler: noop},
		{Name: "alpha", Handler: noop},
		{Name: "mid", Handler: noop},
	})
	if err != nil {
		t.Fatalf("NewToolset: %v", err)
	}
	names := []string{}
	for _, tool := range ts.List() {
		names = append(names, tool.Name)
	}
	if len(names) != 3 || names[0] != "alpha" || names[1] != "mid" || names[2] != "zeta" {
		t.Fatalf("list not sorted: %v", names)
	}
}
