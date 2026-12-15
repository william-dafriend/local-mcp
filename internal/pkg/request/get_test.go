package request

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestGetAppendsValues(t *testing.T) {
	var query string
	var failOnNoSlot string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		failOnNoSlot = r.URL.Query().Get("fail_on_no_slot")
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	values := url.Values{"fail_on_no_slot": []string{"1"}}

	decoded, err := Get(context.Background(), srv.Client(), srv.URL, values, 1<<20, parseText, nil)
	if err != nil {
		t.Fatalf("get: %v", err)
	}

	if query != "fail_on_no_slot=1" {
		t.Fatalf("query = %q, want %q", query, "fail_on_no_slot=1")
	}
	if failOnNoSlot != "1" {
		t.Fatalf("fail_on_no_slot = %q, want %q", failOnNoSlot, "1")
	}
	if decoded != "ok" {
		t.Fatalf("decoded = %q, want %q", decoded, "ok")
	}
}

func TestGetEncodesMultipleValues(t *testing.T) {
	var query string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	values := url.Values{"b": []string{"2"}, "a": []string{"1"}}

	if _, err := Get(context.Background(), srv.Client(), srv.URL, values, 1<<20, parseText, nil); err != nil {
		t.Fatalf("get: %v", err)
	}

	if query != "a=1&b=2" {
		t.Fatalf("query = %q, want %q", query, "a=1&b=2")
	}
}

func TestGetWithoutValues(t *testing.T) {
	var query string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	for _, values := range []url.Values{nil, url.Values{}} {
		query = ""
		if _, err := Get(context.Background(), srv.Client(), srv.URL, values, 1<<20, parseText, nil); err != nil {
			t.Fatalf("get: %v", err)
		}
		if query != "" {
			t.Fatalf("empty values should leave the url bare, got %q", query)
		}
	}
}
