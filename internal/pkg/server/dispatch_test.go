package server

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	clientprom "github.com/prometheus/client_golang/prometheus"
)

func echoHandler(_ context.Context, arguments json.RawMessage) ([]Content, error) {
	var input struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(arguments, &input); err != nil {
		return nil, err
	}
	return []Content{{Type: "text", Text: input.Text}}, nil
}

func testToolset(t *testing.T) Toolset {
	t.Helper()
	ts, err := NewToolset([]Tool{
		{
			Name:        "echo",
			Description: "Echo the text argument",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
			Handler:     echoHandler,
		},
		{
			Name: "boom",
			Handler: func(_ context.Context, _ json.RawMessage) ([]Content, error) {
				return nil, fmt.Errorf("kaboom")
			},
		},
	})
	if err != nil {
		t.Fatalf("NewToolset: %v", err)
	}
	return ts
}

func testState(t *testing.T) State {
	t.Helper()
	state, err := NewState(ServerInfo{Name: "test-server", Version: "0.0.0"}, "be nice", testToolset(t))
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	return state
}

func request(id json.RawMessage, method string, params string) Request {
	return Request{
		JsonRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  json.RawMessage(params),
	}
}

func TestDispatchInitialize(t *testing.T) {
	state := testState(t)
	outcome, err := Dispatch(context.Background(), state, request(json.RawMessage(`1`), methodInitialize, `{"protocolVersion":"2025-11-25"}`))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if !outcome.State.Initialized() {
		t.Fatal("state should be initialized after initialize")
	}
	var result initializeResult
	if err := json.Unmarshal(mustMarshal(t, outcome.Response.Result), &result); err != nil {
		t.Fatalf("result: %v", err)
	}
	if result.ProtocolVersion != ProtocolVersion {
		t.Fatalf("protocolVersion = %q, want %q", result.ProtocolVersion, ProtocolVersion)
	}
	if result.ServerInfo.Name != "test-server" {
		t.Fatalf("serverInfo.name = %q", result.ServerInfo.Name)
	}
	if result.Instructions != "be nice" {
		t.Fatalf("instructions = %q", result.Instructions)
	}
}

func TestDispatchRejectsRequestsBeforeInitialize(t *testing.T) {
	state := testState(t)
	_, err := Dispatch(context.Background(), state, request(json.RawMessage(`1`), methodToolsList, ""))
	var pe *ProtocolError
	if err == nil || !asProtocolError(err, &pe) || pe.Code != ErrCodeInvalidRequest {
		t.Fatalf("expected invalid-request protocol error, got %v", err)
	}
}

func TestDispatchInitializedNotification(t *testing.T) {
	state := testState(t)
	outcome, err := Dispatch(context.Background(), state, Request{JsonRPC: "2.0", Method: methodInitialized})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if outcome.Response != nil {
		t.Fatal("notifications must not produce a response")
	}
	if !outcome.State.Initialized() {
		t.Fatal("notifications/initialized should mark state initialized")
	}
}

func TestDispatchToolsList(t *testing.T) {
	state := testState(t).WithInitialized()
	outcome, err := Dispatch(context.Background(), state, request(json.RawMessage(`2`), methodToolsList, ""))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	var result struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(mustMarshal(t, outcome.Response.Result), &result); err != nil {
		t.Fatalf("result: %v", err)
	}
	names := []string{result.Tools[0].Name, result.Tools[1].Name}
	if names[0] != "boom" || names[1] != "echo" {
		t.Fatalf("tools not sorted by name: %v", names)
	}
}

func TestDispatchToolsCallSuccess(t *testing.T) {
	state := testState(t).WithInitialized()
	outcome, err := Dispatch(context.Background(), state, request(json.RawMessage(`3`), methodToolsCall, `{"name":"echo","arguments":{"text":"hi"}}`))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	var result CallResult
	if err := json.Unmarshal(mustMarshal(t, outcome.Response.Result), &result); err != nil {
		t.Fatalf("result: %v", err)
	}
	if result.IsError {
		t.Fatal("expected success result")
	}
	if result.Content[0].Text != "hi" {
		t.Fatalf("content = %q", result.Content[0].Text)
	}
}

func TestDispatchToolsCallHandlerError(t *testing.T) {
	state := testState(t).WithInitialized()
	outcome, err := Dispatch(context.Background(), state, request(json.RawMessage(`4`), methodToolsCall, `{"name":"boom"}`))
	if err != nil {
		t.Fatalf("handler errors must not become protocol errors: %v", err)
	}
	var result CallResult
	if err := json.Unmarshal(mustMarshal(t, outcome.Response.Result), &result); err != nil {
		t.Fatalf("result: %v", err)
	}
	if !result.IsError || result.Content[0].Text != "kaboom" {
		t.Fatalf("expected isError result with kaboom, got %+v", result)
	}
}

func TestDispatchToolsCallUnknownTool(t *testing.T) {
	state := testState(t).WithInitialized()
	_, err := Dispatch(context.Background(), state, request(json.RawMessage(`5`), methodToolsCall, `{"name":"nope"}`))
	var pe *ProtocolError
	if err == nil || !asProtocolError(err, &pe) || pe.Code != ErrCodeInvalidParams {
		t.Fatalf("expected invalid-params protocol error, got %v", err)
	}
}

func TestDispatchPing(t *testing.T) {
	state := testState(t).WithInitialized()
	outcome, err := Dispatch(context.Background(), state, request(json.RawMessage(`6`), methodPing, ""))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if outcome.Response.Error != nil {
		t.Fatalf("ping failed: %+v", outcome.Response.Error)
	}
}

func TestDispatchUnknownMethod(t *testing.T) {
	state := testState(t).WithInitialized()
	_, err := Dispatch(context.Background(), state, request(json.RawMessage(`7`), "bogus/method", ""))
	var pe *ProtocolError
	if err == nil || !asProtocolError(err, &pe) || pe.Code != ErrCodeMethodNotFound {
		t.Fatalf("expected method-not-found protocol error, got %v", err)
	}
}

func TestDispatchBadJsonRPCVersion(t *testing.T) {
	state := testState(t).WithInitialized()
	req := request(json.RawMessage(`8`), methodPing, "")
	req.JsonRPC = "1.0"
	_, err := Dispatch(context.Background(), state, req)
	var pe *ProtocolError
	if err == nil || !asProtocolError(err, &pe) || pe.Code != ErrCodeInvalidRequest {
		t.Fatalf("expected invalid-request protocol error, got %v", err)
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return data
}

func asProtocolError(err error, target **ProtocolError) bool {
	pe, ok := err.(*ProtocolError)
	if ok {
		*target = pe
	}
	return ok
}

func counterFor(t *testing.T, family, status, method string) float64 {
	t.Helper()
	families, err := clientprom.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	for _, metricFamily := range families {
		if metricFamily.GetName() != family {
			continue
		}
		for _, metric := range metricFamily.GetMetric() {
			gotStatus, gotMethod := "", ""
			for _, label := range metric.GetLabel() {
				switch label.GetName() {
				case "status":
					gotStatus = label.GetValue()
				case "method":
					gotMethod = label.GetValue()
				}
			}
			if gotStatus == status && gotMethod == method {
				return metric.GetCounter().GetValue()
			}
		}
	}
	return 0
}

func histogramSamples(t *testing.T, family string) uint64 {
	t.Helper()
	families, err := clientprom.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	var total uint64
	for _, metricFamily := range families {
		if metricFamily.GetName() == family {
			for _, metric := range metricFamily.GetMetric() {
				if metric.GetHistogram() != nil {
					total += metric.GetHistogram().GetSampleCount()
				}
			}
		}
	}
	return total
}

func TestDispatchRecordsMetrics(t *testing.T) {
	state := testState(t).WithInitialized()
	ctx := context.Background()

	okBefore := counterFor(t, "mcp_requests_total", "ok", methodPing)
	errBefore := counterFor(t, "mcp_requests_total", "error", "no-such-method")
	latencyBefore := histogramSamples(t, "mcp_request_duration_seconds")

	if _, err := Dispatch(ctx, state, request(json.RawMessage(`1`), methodPing, "")); err != nil {
		t.Fatalf("Dispatch ping: %v", err)
	}
	if _, err := Dispatch(ctx, state, request(json.RawMessage(`2`), "no-such-method", "")); err == nil {
		t.Fatal("Dispatch with unknown method should return an error")
	}

	if got := counterFor(t, "mcp_requests_total", "ok", methodPing); got != okBefore+1 {
		t.Fatalf("ok/ping counter = %v, want %v", got, okBefore+1)
	}
	if got := counterFor(t, "mcp_requests_total", "error", "no-such-method"); got != errBefore+1 {
		t.Fatalf("error counter = %v, want %v", got, errBefore+1)
	}
	if got := histogramSamples(t, "mcp_request_duration_seconds"); got != latencyBefore+2 {
		t.Fatalf("latency samples = %v, want %v", got, latencyBefore+2)
	}
}

func TestRequestLabels(t *testing.T) {
	labels := requestLabels(methodPing, nil)
	if labels["status"] != "ok" || labels["method"] != methodPing {
		t.Fatalf("requestLabels(ping, nil) = %v", labels)
	}
	labels = requestLabels(methodPing, fmt.Errorf("boom"))
	if labels["status"] != "error" || labels["method"] != methodPing {
		t.Fatalf("requestLabels(ping, err) = %v", labels)
	}
}

func TestStateLabels(t *testing.T) {
	got := labels(ServerInfo{Name: "test-server", Version: "1.2.3"})
	if got["name"] != "test-server" || got["version"] != "1.2.3" || len(got) != 2 {
		t.Fatalf("labels = %v, want exactly name=test-server version=1.2.3", got)
	}
}

func counterForLabels(t *testing.T, family string, want map[string]string) float64 {
	t.Helper()
	families, err := clientprom.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	for _, metricFamily := range families {
		if metricFamily.GetName() != family {
			continue
		}
		for _, metric := range metricFamily.GetMetric() {
			if metric.GetCounter() == nil {
				continue
			}
			got := map[string]string{}
			for _, label := range metric.GetLabel() {
				got[label.GetName()] = label.GetValue()
			}
			match := true
			for name, value := range want {
				if got[name] != value {
					match = false
					break
				}
			}
			if match {
				return metric.GetCounter().GetValue()
			}
		}
	}
	return 0
}

func TestDispatchRecordsServerLabels(t *testing.T) {
	state := testState(t).WithInitialized()
	ctx := context.Background()

	want := map[string]string{
		"status":  "ok",
		"method":  methodPing,
		"name":    "test-server",
		"version": "0.0.0",
	}
	before := counterForLabels(t, "mcp_requests_total", want)

	if _, err := Dispatch(ctx, state, request(json.RawMessage(`9`), methodPing, "")); err != nil {
		t.Fatalf("Dispatch ping: %v", err)
	}

	if got := counterForLabels(t, "mcp_requests_total", want); got != before+1 {
		t.Fatalf("ok/ping counter with server labels = %v, want %v", got, before+1)
	}
}

func histogramSumFor(t *testing.T, family string, want map[string]string) float64 {
	t.Helper()
	families, err := clientprom.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	for _, metricFamily := range families {
		if metricFamily.GetName() != family {
			continue
		}
		for _, metric := range metricFamily.GetMetric() {
			if metric.GetHistogram() == nil {
				continue
			}
			got := map[string]string{}
			for _, label := range metric.GetLabel() {
				got[label.GetName()] = label.GetValue()
			}
			match := true
			for name, value := range want {
				if got[name] != value {
					match = false
					break
				}
			}
			if match {
				return metric.GetHistogram().GetSampleSum()
			}
		}
	}
	return 0
}

// TestDispatchLatencyIsInjectable proves elapsed time is derived from the state
// clock rather than wall time. A ping reads the clock twice: once for the start
// and once for elapsed, so injecting a clock makes the recorded latency exactly
// predictable. Reverting elapsed to time.Since fails this test.
func TestDispatchLatencyIsInjectable(t *testing.T) {
	const delta = 90 * time.Second

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	reads := 0
	state := testState(t).WithInitialized()
	state.now = func() time.Time {
		reads++
		if reads == 1 {
			return base
		}
		return base.Add(delta)
	}

	want := map[string]string{
		"status":  "ok",
		"method":  methodPing,
		"name":    "test-server",
		"version": "0.0.0",
	}
	before := histogramSumFor(t, "mcp_request_duration_seconds", want)

	if _, err := Dispatch(context.Background(), state, request(json.RawMessage(`9`), methodPing, "")); err != nil {
		t.Fatalf("Dispatch ping: %v", err)
	}

	diff := histogramSumFor(t, "mcp_request_duration_seconds", want) - before
	limit := delta.Seconds()
	if diff < limit-1e-9 || diff > limit+1e-9 {
		t.Fatalf("recorded latency = %v, want %v; elapsed is not derived from the injected clock", diff, delta)
	}
}

// TestToolLatencyIsInjectable covers the handler-only timing in dispatchToolCall.
// A tools/call reads the clock four times: dispatch start, handler start, handler
// elapsed, dispatch elapsed. Returning base for the first two reads and base+delta
// thereafter makes the handler observation exactly delta.
func TestToolLatencyIsInjectable(t *testing.T) {
	const delta = 90 * time.Second

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	reads := 0
	state := testState(t).WithInitialized()
	state.now = func() time.Time {
		reads++
		if reads <= 2 {
			return base
		}
		return base.Add(delta)
	}

	want := map[string]string{"name": "echo", "success": "true"}
	before := histogramSumFor(t, "mcp_tool_duration_seconds", want)

	if _, err := Dispatch(context.Background(), state, request(json.RawMessage(`9`), methodToolsCall, `{"name":"echo","arguments":{"text":"hi"}}`)); err != nil {
		t.Fatalf("Dispatch echo: %v", err)
	}

	diff := histogramSumFor(t, "mcp_tool_duration_seconds", want) - before
	limit := delta.Seconds()
	if diff < limit-1e-9 || diff > limit+1e-9 {
		t.Fatalf("recorded tool latency = %v, want %v; elapsed is not derived from the injected clock", diff, delta)
	}
}
