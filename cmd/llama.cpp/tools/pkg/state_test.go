package pkg

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

const slotBody = `[{"id": 0, "id_task": 7, "n_ctx": 4096, "is_processing": true, "next_token": {"n_remain": 12, "n_decoded": 3}}]`

func slotServer(t *testing.T, query *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*query = r.URL.Query().Get("fail_on_no_slot")
		if _, err := w.Write([]byte(slotBody)); err != nil {
			t.Fatalf("write body: %v", err)
		}
	}))
}

func TestSlotsSendsFailOnNoSlot(t *testing.T) {
	query := ""
	srv := slotServer(t, &query)
	defer srv.Close()

	state := State{slotsUrl: srv.URL, maxSize: MAXSIZE, client: srv.Client()}
	result, err := state.Slots(context.Background(), json.RawMessage(`{"fail_on_no_slot": true}`))
	if err != nil {
		t.Fatalf("slots should succeed, got %v", err)
	}
	if query != "1" {
		t.Fatalf("fail_on_no_slot should reach the server, got %q", query)
	}
	if len(result) != 1 ||
		result[0].Text != "slot 0: processing (task 7, ctx 4096, decoded 3, remaining 12)" {
		t.Fatalf("unexpected content: %v", result)
	}
}

func TestSlotsWithoutArgs(t *testing.T) {
	query := ""
	srv := slotServer(t, &query)
	defer srv.Close()

	state := State{slotsUrl: srv.URL, maxSize: MAXSIZE, client: srv.Client()}
	result, err := state.Slots(context.Background(), nil)
	if err != nil {
		t.Fatalf("slots should succeed, got %v", err)
	}
	if query != "" {
		t.Fatalf("no arguments should send no query param, got %q", query)
	}
	if len(result) != 1 {
		t.Fatalf("unexpected content: %v", result)
	}
}

func TestSlotsInvalidArgs(t *testing.T) {
	query := ""
	srv := slotServer(t, &query)
	defer srv.Close()

	state := State{slotsUrl: srv.URL, maxSize: MAXSIZE, client: srv.Client()}
	result, err := state.Slots(context.Background(), json.RawMessage("not json"))
	if err == nil {
		t.Fatal("malformed arguments should return an error")
	}
	if len(result) != 0 {
		t.Fatalf("malformed arguments should return no content, got %v", result)
	}
}
