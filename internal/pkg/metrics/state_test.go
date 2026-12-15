package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

func TestParse(t *testing.T) {
	lines, err := parse([]byte("# HELP foo bar\nllamacpp:tokens_total 5\nprocess_cpu 0.1\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := []string{"# HELP foo bar", "llamacpp:tokens_total 5", "process_cpu 0.1", ""}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines %v, want %d", len(lines), lines, len(want))
	}
	for i, w := range want {
		if lines[i] != w {
			t.Fatalf("line %d = %q, want %q", i, lines[i], w)
		}
	}
}

func TestParseEmpty(t *testing.T) {
	lines, err := parse(nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("lines = %v, want none", lines)
	}
}

func TestFilter(t *testing.T) {
	data := []string{
		"# HELP foo bar",
		"# TYPE foo counter",
		"llamacpp:tokens_total 5\n",
		"process_cpu 0.1",
		"",
		"llamacpp:kv_count 2",
	}

	lines, err := filter(data, func(string) bool { return true }, func(uint) bool { return false })
	if err != nil {
		t.Fatalf("filter: %v", err)
	}

	want := []string{"llamacpp:tokens_total 5", "process_cpu 0.1", "llamacpp:kv_count 2"}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines %v, want %d", len(lines), lines, len(want))
	}
	for i, w := range want {
		if lines[i] != w {
			t.Fatalf("line %d = %q, want %q", i, lines[i], w)
		}
	}
}

func TestFilterPrefix(t *testing.T) {
	data := []string{"llamacpp:a 1", "other:b 2", "llamacpp:c 3"}

	p := params{Prefix: "llamacpp:"}
	lines, err := filter(data, p.Filter, p.Limited)
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if len(lines) != 2 || lines[0] != "llamacpp:a 1" || lines[1] != "llamacpp:c 3" {
		t.Fatalf("filtered lines = %v", lines)
	}
}

func TestFilterLimit(t *testing.T) {
	data := []string{"llamacpp:a 1", "llamacpp:b 2", "llamacpp:c 3"}

	p := params{Limit: 2}
	lines, err := filter(data, p.Filter, p.Limited)
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if len(lines) != 2 || lines[0] != "llamacpp:a 1" || lines[1] != "llamacpp:b 2" {
		t.Fatalf("limited lines = %v, want first 2", lines)
	}
}

func TestMaxSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("aaaa\nbbbb\ncccc\n"))
	}))
	defer srv.Close()

	s := State{Url: srv.URL, Client: srv.Client(), MaxSize: 9}
	lines, err := s.data(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("data: %v", err)
	}
	if len(lines) != 2 || lines[0] != "aaaa" || lines[1] != "bbbb" {
		t.Fatalf("lines = %v, want the body truncated to MaxSize", lines)
	}
}

func TestDataCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("llamacpp:a 1\n"))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	s := State{Url: srv.URL, Client: srv.Client(), MaxSize: 1 << 20}
	if _, err := s.data(ctx, json.RawMessage(`{}`)); !errors.Is(err, context.Canceled) {
		t.Fatalf("data error = %v, want context.Canceled", err)
	}
}

func TestData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("# comment\nllamacpp:tokens_total 5\nprocess_cpu 0.1\n"))
	}))
	defer srv.Close()

	s := State{Url: srv.URL, Client: srv.Client(), MaxSize: 1 << 20}
	input, err := json.Marshal(params{Prefix: "llamacpp:"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	lines, err := s.data(context.Background(), input)
	if err != nil {
		t.Fatalf("data: %v", err)
	}
	if len(lines) != 1 || lines[0] != "llamacpp:tokens_total 5" {
		t.Fatalf("lines = %v", lines)
	}
}

func TestDataInvalidInput(t *testing.T) {
	s := State{Url: "http://unused.invalid", Client: &http.Client{}}
	if _, err := s.data(context.Background(), json.RawMessage(`not json`)); err == nil {
		t.Fatal("expected unmarshal error")
	}
}

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("# comment\nllamacpp:a 1\nllamacpp:b 2\n"))
	}))
	defer srv.Close()

	s := State{Url: srv.URL, Client: srv.Client(), MaxSize: 1 << 20}
	input, err := json.Marshal(params{Prefix: "llamacpp:"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	res, err := s.Get(context.Background(), input)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(res) != 2 || res[0].Text != "llamacpp:a 1" || res[1].Text != "llamacpp:b 2" {
		t.Fatalf("content = %v", res)
	}
}

func TestGetLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("llamacpp:a 1\nllamacpp:b 2\nllamacpp:c 3\n"))
	}))
	defer srv.Close()

	s := State{Url: srv.URL, Client: srv.Client(), MaxSize: 1 << 20}
	input, err := json.Marshal(params{Prefix: "llamacpp:", Limit: 1})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	res, err := s.Get(context.Background(), input)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(res) != 1 || res[0].Text != "llamacpp:a 1" {
		t.Fatalf("content = %v, want only the first line", res)
	}
}

func TestGetInvalidInput(t *testing.T) {
	s := State{Url: "http://unused.invalid", Client: &http.Client{}}

	res, err := s.Get(context.Background(), json.RawMessage(`{bad`))
	if err == nil {
		t.Fatal("expected error")
	}
	if len(res) != 0 {
		t.Fatalf("content = %v, want none on error", res)
	}
}

func TestErrorResult(t *testing.T) {
	res := server.ErrorResult(errors.New("boom"))
	if !res.IsError {
		t.Fatal("IsError = false, want true")
	}
	if len(res.Content) != 1 || res.Content[0].Text != "boom" {
		t.Fatalf("content = %v", res.Content)
	}
}

func TestContent(t *testing.T) {
	c := content([]string{"a", "b"})
	if len(c) != 2 || c[0].Text != "a" || c[1].Text != "b" {
		t.Fatalf("content = %v", c)
	}
	if c[0].Type != "text" || c[1].Type != "text" {
		t.Fatalf("content = %v, want text content", c)
	}
}
