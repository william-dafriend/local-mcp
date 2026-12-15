package server

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ProtocolVersion is the MCP protocol version this server implements.
const ProtocolVersion = "2025-11-25"

const (
	ErrCodeParse          = -32700
	ErrCodeInvalidRequest = -32600
	ErrCodeMethodNotFound = -32601
	ErrCodeInvalidParams  = -32602
	ErrCodeInternal       = -32603
)

// ProtocolError is a JSON-RPC level error carrying a standard error code.
type ProtocolError struct {
	Code    int
	Message string
}

func (e *ProtocolError) Error() string {
	return fmt.Sprintf("mcp error %d: %s", e.Code, e.Message)
}

func protocolError(code int, message string) *ProtocolError {
	return &ProtocolError{Code: code, Message: message}
}

// Request is an inbound JSON-RPC request or notification.
type Request struct {
	JsonRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// IsNotification reports whether the message carries no id.
func (r Request) IsNotification() bool {
	return len(r.ID) == 0 || string(r.ID) == "null"
}

// Response is an outbound JSON-RPC response.
type Response struct {
	JsonRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError is the error payload of a JSON-RPC response.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func resultResponse(id json.RawMessage, result any) Response {
	return Response{JsonRPC: "2.0", ID: id, Result: result}
}

func errorResponse(id json.RawMessage, err error) Response {
	var pe *ProtocolError
	if !errors.As(err, &pe) {
		pe = protocolError(ErrCodeInternal, err.Error())
	}
	return Response{JsonRPC: "2.0", ID: id, Error: &RPCError{Code: pe.Code, Message: pe.Message}}
}

func ptr[T any](v T) *T {
	return &v
}
