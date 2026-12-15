package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
)

const (
	maxMessageBytes   = 4 << 20
	initialScanBuffer = 1 << 10
)

// Serve runs the stdio transport loop: newline-delimited JSON-RPC on
// stdin/stdout, logging on stderr. This is the impure shell; all domain
// logic is delegated to the pure Dispatch core.
func Serve(ctx context.Context, state State, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	logger := log.New(stderr, "mcp: ", log.LstdFlags)
	encoder := json.NewEncoder(stdout)
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, initialScanBuffer), maxMessageBytes)

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return fmt.Errorf("read stdin: %w", err)
			}
			return nil
		}
		response, nextState := handleMessage(ctx, state, scanner.Bytes(), logger)
		state = nextState
		if response == nil {
			continue
		}
		if err := encoder.Encode(response); err != nil {
			return fmt.Errorf("write stdout: %w", err)
		}
	}
}

func handleMessage(ctx context.Context, state State, line []byte, logger *log.Logger) (*Response, State) {
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		return ptr(errorResponse(json.RawMessage("null"), protocolError(ErrCodeParse, "invalid JSON-RPC message"))), state
	}
	outcome, err := Dispatch(ctx, state, req)
	if err != nil {
		if req.IsNotification() {
			logger.Printf("dropping notification %q: %v", req.Method, err)
			return nil, state
		}
		return ptr(errorResponse(req.ID, err)), state
	}
	return outcome.Response, outcome.State
}
