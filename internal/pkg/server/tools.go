package server

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ToolHandler executes a tool call with the raw JSON arguments.
type ToolHandler func(ctx context.Context, arguments json.RawMessage) ([]Content, error)

// Tool is an immutable tool definition registered with the server.
type Tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"inputSchema"`
	Handler     ToolHandler    `json:"-"`
}

// Content is one item of a tool call result.
type Content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// CallResult is the result payload of a tools/call response.
type CallResult struct {
	Content []Content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

// TextContent builds a successful text result.
func TextContent(text string) CallResult {
	return CallResult{Content: []Content{{Type: "text", Text: text}}}
}

// ErrorContent builds a failed result; tool-level errors belong here,
// not in a protocol-level error response.
func ErrorContent(text string) CallResult {
	return CallResult{Content: []Content{{Type: "text", Text: text}}, IsError: true}
}

// Toolset is an immutable, name-indexed collection of tools.
type Toolset struct {
	tools map[string]Tool
}

// NewToolset builds a Toolset from tool definitions, rejecting invalid ones.
func NewToolset(tools []Tool) (Toolset, error) {
	byName := make(map[string]Tool, len(tools))
	for _, tool := range tools {
		if tool.Name == "" {
			return Toolset{}, fmt.Errorf("tool name is required")
		}
		if tool.Handler == nil {
			return Toolset{}, fmt.Errorf("tool %q has no handler", tool.Name)
		}
		if _, exists := byName[tool.Name]; exists {
			return Toolset{}, fmt.Errorf("duplicate tool %q", tool.Name)
		}
		if tool.InputSchema == nil {
			tool.InputSchema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		byName[tool.Name] = tool
	}
	return Toolset{tools: byName}, nil
}

// Lookup finds a tool by name.
func (ts Toolset) Lookup(name string) (Tool, bool) {
	tool, ok := ts.tools[name]
	return tool, ok
}

// List returns all tools sorted by name for deterministic output.
func (ts Toolset) List() []Tool {
	tools := slices.Collect(maps.Values(ts.tools))
	slices.SortFunc(tools, func(a, b Tool) int {
		return strings.Compare(a.Name, b.Name)
	})
	return tools
}
