package pkg

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// delegateState points Delegate at a test server standing in for the mesh.
func delegateState(t *testing.T, reply string) State {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return State{client: srv.Client(), delegateUrl: srv.URL}
}

const answerReply = `{"model":"gemma","choices":[{"message":{"content":"PONG"}}],"usage":{"prompt_tokens":12,"completion_tokens":1}}`

// The mesh reports token counts as JSON numbers. Typing them as strings makes
// every real completion fail to decode, so delegate could never answer.
func TestDelegateDecodesNumericTokenUsage(t *testing.T) {
	s := delegateState(t, answerReply)
	content, err := s.Delegate(context.Background(), json.RawMessage(`{"prompt":"Reply with one word","model":"gemma","max_tokens":64}`))
	if err != nil {
		t.Fatalf("delegate against numeric usage: %v", err)
	}
	if len(content) != 1 || content[0].Type != "text" || content[0].Text != "PONG" {
		t.Fatalf("the answer alone should be the content, got %v", content)
	}
}

func TestDelegateReturnsTheAnswerNotTheRawCompletion(t *testing.T) {
	s := delegateState(t, answerReply)
	content, err := s.Delegate(context.Background(), json.RawMessage(`{"prompt":"ping","model":"gemma"}`))
	if err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if strings.Contains(content[0].Text, "prompt_tokens") {
		t.Fatalf("the raw completion JSON should not leak into the answer, got %q", content[0].Text)
	}
}

// A completion that spent its whole budget on reasoning has no answer to hand
// back, so the call fails instead of returning an empty text block.
func TestDelegateRejectsReasoningWithoutAnswer(t *testing.T) {
	s := delegateState(t, `{"model":"gemma","choices":[{"message":{"content":""}}],"reasoning":"thought it through","usage":{"prompt_tokens":9,"completion_tokens":30}}`)
	_, err := s.Delegate(context.Background(), json.RawMessage(`{"prompt":"ping","model":"gemma","max_tokens":30}`))
	if err == nil {
		t.Fatal("reasoning with no answer should trip the guard")
	}
	if !strings.Contains(err.Error(), "30") {
		t.Fatalf("the error should name the max_tokens sent, not a pointer address, got %q", err)
	}
}

// reasoning_content is the other field carrying reasoning, and must guard the
// same way. An unset max_tokens reports the default actually sent.
func TestDelegateRejectsReasoningContentWithoutAnswer(t *testing.T) {
	s := delegateState(t, `{"model":"gemma","choices":[{"message":{"content":""}}],"reasoning_content":"thought it through","usage":{"prompt_tokens":9,"completion_tokens":30}}`)
	_, err := s.Delegate(context.Background(), json.RawMessage(`{"prompt":"ping","model":"gemma"}`))
	if err == nil {
		t.Fatal("reasoning_content with no answer should trip the guard too")
	}
	if !strings.Contains(err.Error(), "1024") {
		t.Fatalf("an unset max_tokens should report the default it sent, got %q", err)
	}
}

// An answer that happens to carry reasoning is a good result, not a budget
// overrun. The guard used to reject exactly this case.
func TestDelegateAcceptsAnswerAlongsideReasoning(t *testing.T) {
	s := delegateState(t, `{"model":"gemma","choices":[{"message":{"content":"PONG"}}],"reasoning":"thought it through","usage":{"prompt_tokens":9,"completion_tokens":30}}`)
	content, err := s.Delegate(context.Background(), json.RawMessage(`{"prompt":"ping","model":"gemma","max_tokens":30}`))
	if err != nil {
		t.Fatalf("an answer alongside reasoning must not be rejected: %v", err)
	}
	if content[0].Text != "PONG" {
		t.Fatalf("the answer should come through intact, got %q", content[0].Text)
	}
}

// Unreadable files used to be swallowed, sending an empty payload as if the
// caller had asked for a bare prompt.
func TestDelegateRejectsUnreadableFiles(t *testing.T) {
	s := delegateState(t, answerReply)
	_, err := s.Delegate(context.Background(), json.RawMessage(`{"prompt":"ping","model":"gemma","files":["/definitely/not/here.txt"]}`))
	if err == nil {
		t.Fatal("an unreadable file must fail the call, not be skipped")
	}
	if !strings.Contains(err.Error(), "Cannot read file") {
		t.Fatalf("the error should name the unreadable file, got %q", err)
	}
}

func TestEffectiveMaxTokens(t *testing.T) {
	if got := effectiveMaxTokens(delegate{}); got != 1024 {
		t.Fatalf("unset max_tokens should fall back to the default, got %v", got)
	}
	if got := effectiveMaxTokens(delegate{MaxTokens: ptr(256)}); got != 256 {
		t.Fatalf("a set max_tokens should win, got %v", got)
	}
	if got := effectiveMaxTokens(delegate{MaxTokens: ptr(0)}); got != 1024 {
		t.Fatalf("a zero max_tokens should fall back to the default, got %v", got)
	}
}

func ptr[T any](v T) *T { return &v }