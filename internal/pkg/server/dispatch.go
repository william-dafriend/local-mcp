package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/william-dafriend/local-mcp/internal/pkg/prometheus"
)

const (
	methodInitialize  = "initialize"
	methodInitialized = "notifications/initialized"
	methodToolsList   = "tools/list"
	methodToolsCall   = "tools/call"
	methodPing        = "ping"
)

// Outcome is the result of handling one request: an optional response
// (nil for notifications) and the next immutable state.
type Outcome struct {
	Response *Response
	State    State
}

// Dispatch is the pure core: it routes a decoded request against the
// current state and returns the response and state transition. All I/O
// lives at the stdio boundary, never here. Every call is recorded in the
// Prometheus metrics: a counted request (status ok or error) and a
// latency observation.
func Dispatch(ctx context.Context, state State, req Request) (Outcome, error) {
	start := state.now()
	outcome, err := dispatchRequest(ctx, state, req)
	labels := prometheus.MergeLabels(requestLabels(req.Method, err), state.labels)
	prometheus.RecordRequest(labels, state.elapsed(start))
	return outcome, err
}

func requestLabels(method string, err error) map[string]string {
	status := "ok"
	if err != nil {
		status = "error"
	}
	return map[string]string{"status": status, "method": method}
}

func dispatchRequest(ctx context.Context, state State, req Request) (Outcome, error) {
	if req.JsonRPC != "2.0" {
		return Outcome{}, protocolError(ErrCodeInvalidRequest, `jsonrpc must be "2.0"`)
	}
	if req.Method == methodInitialize {
		return dispatchInitialize(state, req), nil
	}
	if req.IsNotification() {
		// prometheus.RecordNotification()
		return dispatchNotification(state, req), nil
	}
	if !state.Initialized() {
		return Outcome{}, protocolError(ErrCodeInvalidRequest, "server not initialized")
	}
	switch req.Method {
	case methodToolsList:
		return Outcome{Response: ptr(resultResponse(req.ID, json.RawMessage(state.toolsListJSON))), State: state}, nil
	case methodToolsCall:
		return dispatchToolCall(ctx, state, req)
	case methodPing:
		return Outcome{Response: ptr(resultResponse(req.ID, map[string]any{})), State: state}, nil
	default:
		return Outcome{}, protocolError(ErrCodeMethodNotFound, fmt.Sprintf("unknown method %q", req.Method))
	}

}

type initializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

type serverCapabilities struct {
	Tools map[string]any `json:"tools"`
}

type initializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    serverCapabilities `json:"capabilities"`
	ServerInfo      ServerInfo         `json:"serverInfo"`
	Instructions    string             `json:"instructions,omitempty"`
}

func dispatchInitialize(state State, req Request) Outcome {
	var params initializeParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return Outcome{Response: ptr(errorResponse(req.ID, protocolError(ErrCodeInvalidParams, "invalid initialize params"))), State: state}
		}
	}
	result := initializeResult{
		ProtocolVersion: ProtocolVersion,
		Capabilities:    serverCapabilities{Tools: map[string]any{}},
		ServerInfo:      state.serverInfo,
		Instructions:    state.instructions,
	}
	return Outcome{Response: ptr(resultResponse(req.ID, result)), State: state.WithInitialized()}
}

func dispatchNotification(state State, req Request) Outcome {
	if req.Method == methodInitialized {
		return Outcome{State: state.WithInitialized()}
	}
	return Outcome{State: state}
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func dispatchToolCall(ctx context.Context, state State, req Request) (Outcome, error) {
	var params toolCallParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return Outcome{}, protocolError(ErrCodeInvalidParams, "invalid tools/call params")
		}
	}
	if params.Name == "" {
		return Outcome{}, protocolError(ErrCodeInvalidParams, "tool name is required")
	}
	tool, ok := state.tools.Lookup(params.Name)
	if !ok {
		return Outcome{}, protocolError(ErrCodeInvalidParams, fmt.Sprintf("unknown tool %q", params.Name))
	}
	start := state.now()
	content, err := tool.Handler(ctx, params.Arguments)
	end := state.elapsed(start)
	labels := map[string]string{
		"name":    tool.Name,
		"success": strconv.FormatBool(err == nil),
	}
	prometheus.RecordToolLatency(labels, end)

	if err != nil {
		return Outcome{Response: ptr(resultResponse(req.ID, ErrorContent(err.Error()))), State: state}, nil
	}
	result := CallResult{
		Content: content,
	}
	return Outcome{Response: ptr(resultResponse(req.ID, result)), State: state}, nil
}
