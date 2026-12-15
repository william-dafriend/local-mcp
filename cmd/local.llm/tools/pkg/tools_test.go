package pkg

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWithStatsFreshWins(t *testing.T) {
	fresh := Model{ID: "qwen4", Stats: map[string]any{"ctx": "8192"}}
	merged := fresh.WithStats(map[string]any{"ctx": "4096", "arch": "amd64"})
	if got := merged.Stats["ctx"]; got != "8192" {
		t.Fatalf("fresh ctx should win, got %v", got)
	}
	if got := merged.Stats["arch"]; got != "amd64" {
		t.Fatalf("cached arch should fill the gap, got %v", got)
	}
	if len(fresh.Stats) != 1 || fresh.Stats["ctx"] != "8192" {
		t.Fatalf("input model stats must stay untouched: %v", fresh.Stats)
	}
}

func TestWithCachedStats(t *testing.T) {
	models := []Model{
		{ID: "qwen4", Stats: map[string]any{"ctx": "8192"}},
		{ID: "kane"},
	}
	cached := []Model{
		{ID: "qwen4", Stats: map[string]any{"ctx": "4096", "arch": "amd64"}},
	}
	merged := withCachedStats(models, cached)
	if got := merged[0].Stats["ctx"]; got != "8192" {
		t.Fatalf("fresh ctx should win, got %v", got)
	}
	if got := merged[0].Stats["arch"]; got != "amd64" {
		t.Fatalf("cached arch should fill the gap, got %v", got)
	}
	if len(merged[1].Stats) != 0 {
		t.Fatalf("unknown model should pass through with no stats, got %v", merged[1].Stats)
	}
	if len(models[0].Stats) != 1 {
		t.Fatalf("input slice must stay untouched: %v", models[0].Stats)
	}
}

func TestFreshCache(t *testing.T) {
	now := time.Now()
	if freshCache(modelsCache{}, now) {
		t.Fatal("empty cache must not be fresh")
	}
	held := []Model{{ID: "qwen4"}}
	if !freshCache(modelsCache{models: held, fetchedAt: now}, now) {
		t.Fatal("cache fetched at now must be fresh")
	}
	if freshCache(modelsCache{models: held, fetchedAt: now.Add(-modelsCacheTTL - time.Second)}, now) {
		t.Fatal("cache older than the TTL must not be fresh")
	}
}

func TestWithCache(t *testing.T) {
	s := State{}
	cache := modelsCache{models: []Model{{ID: "qwen4"}}, fetchedAt: time.Now()}
	next := s.WithCache(cache)
	if len(next.cache.models) != 1 || next.cache.models[0].ID != "qwen4" {
		t.Fatalf("returned state should carry the cache, got %v", next.cache)
	}
	if s.cache.models != nil {
		t.Fatalf("receiver must stay untouched: %v", s.cache)
	}
}

func TestModelsUrlBuildsTheListingEndpoint(t *testing.T) {
	t.Setenv(LOCAL_LLM_BASE_URL, "http://olympus:8793/v1")
	if got := modelsUrl(); got != "http://olympus:8793/v1"+modelsPath {
		t.Fatalf("the listing URL should append the path to the base, got %q", got)
	}
	t.Setenv(LOCAL_LLM_BASE_URL, "http://olympus:8793/v1/")
	if got := modelsUrl(); got != "http://olympus:8793/v1"+modelsPath {
		t.Fatalf("a trailing slash must not double the separator, got %q", got)
	}
}

func TestFetchModelsReadsTheListing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data": [{"id": "gemma"}, {"id": "kane"}]}`))
	}))
	defer srv.Close()

	models, err := fetchModels(context.Background(), srv.Client(), srv.URL+modelsPath)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(models) != 2 || models[0].ID != "gemma" || models[1].ID != "kane" {
		t.Fatalf("expected the served ids in order, got %v", models)
	}
}

func TestFetchModelsNamesTheEndpointOnError(t *testing.T) {
	_, err := fetchModels(context.Background(), http.DefaultClient, "http://127.0.0.1:1/v1"+modelsPath)
	if err == nil {
		t.Fatal("an unreachable mesh must fail the fetch")
	}
	if !strings.Contains(err.Error(), "http://127.0.0.1:1/v1"+modelsPath) {
		t.Fatalf("error should name the endpoint, got %q", err)
	}
}

func TestModelsReplyDecodesTheListing(t *testing.T) {
	models, err := modelsReply([]byte(`{"object": "list", "data": []}`))
	if err != nil {
		t.Fatalf("empty listing: %v", err)
	}
	if len(models) != 0 {
		t.Fatalf("empty listing must yield no models, got %v", models)
	}

	if _, err := modelsReply([]byte("not json")); err == nil {
		t.Fatal("malformed listing must fail to decode")
	}
}

func TestModelsToContentRendersTheServedModels(t *testing.T) {
	content := modelsToContent([]Model{
		{ID: "qwen4", Alias: "coder"},
		{ID: "gemma"},
	})
	if len(content) != 1 {
		t.Fatalf("the reply is one text item, got %v", content)
	}
	want := "- qwen4 (alias: coder)\n- gemma\n- auto: no preferred model is served"
	if content[0].Type != "text" || content[0].Text != want {
		t.Fatalf("each served model gets its own line, got %q", content[0].Text)
	}
}

func TestModelsToContentNamesThePreferredModel(t *testing.T) {
	content := modelsToContent([]Model{{ID: "gemma"}, {ID: "gpt-oss:20b"}})
	want := "\n- auto: currently gpt-oss:20b"
	if !strings.HasSuffix(content[0].Text, want) {
		t.Fatalf("a served preferred model should be named as current, got %q", content[0].Text)
	}
}

func TestModelsToContentOnAnEmptyListing(t *testing.T) {
	content := modelsToContent(nil)
	if len(content) != 1 || content[0].Text != noModelsText {
		t.Fatalf("an empty listing should say the mesh serves nothing, got %v", content)
	}
}
