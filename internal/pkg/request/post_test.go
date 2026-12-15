package request

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type postBody struct {
	Prompt string `json:"prompt"`
}

func TestPostSendsEncodedBody(t *testing.T) {
	var got postBody
	var contentType string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Write([]byte(`{"choices":[{"text":"hi"}]}`))
	}))
	defer srv.Close()

	choices, err := Post(context.Background(), srv.Client(), srv.URL,
		postBody{Prompt: "hey"}, encodeJSON, 1<<20, parseChoices)
	if err != nil {
		t.Fatalf("post: %v", err)
	}

	if got.Prompt != "hey" {
		t.Fatalf("prompt = %q, want %q", got.Prompt, "hey")
	}
	if contentType != "application/json" {
		t.Fatalf("content type = %q, want %q", contentType, "application/json")
	}
	if len(choices) != 1 || choices[0] != "hi" {
		t.Fatalf("choices = %v, want [hi]", choices)
	}
}

func TestPostSendsEncoderBytesVerbatim(t *testing.T) {
	var body string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		body = string(data)
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	encoded, err := Post(context.Background(), srv.Client(), srv.URL,
		postBody{Prompt: "hey"},
		func(data postBody) ([]byte, error) { return []byte("prompt=" + data.Prompt), nil },
		1<<20, parseText)
	if err != nil {
		t.Fatalf("post: %v", err)
	}

	if body != "prompt=hey" {
		t.Fatalf("body = %q, want %q", body, "prompt=hey")
	}
	if encoded != "ok" {
		t.Fatalf("decoded = %q, want %q", encoded, "ok")
	}
}

func TestPostReturnsEncodeError(t *testing.T) {
	encodeErr := errors.New("encode failed")

	_, err := Post(context.Background(), Client(), "http://127.0.0.1:1",
		postBody{Prompt: "hey"},
		func(postBody) ([]byte, error) { return nil, encodeErr },
		1<<20, parseChoices)
	if !errors.Is(err, encodeErr) {
		t.Fatalf("encode error = %v, want %v", err, encodeErr)
	}
}

type choiceReply struct {
	Choices []struct {
		Text string `json:"text"`
	} `json:"choices"`
}

func parseChoices(data []byte) ([]string, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var reply choiceReply
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, err
	}
	texts := make([]string, len(reply.Choices))
	for i := range reply.Choices {
		texts[i] = reply.Choices[i].Text
	}
	return texts, nil
}

func encodeJSON[T any](data T) ([]byte, error) {
	return json.Marshal(data)
}

func parseText(data []byte) (string, error) {
	return string(data), nil
}
