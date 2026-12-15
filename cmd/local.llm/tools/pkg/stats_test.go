package pkg

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// statsServer answers the stats queries with the replies canned per stat name,
// and checks that they arrive at the query path carrying the auth header.
// A stat with no canned reply answers an empty success vector, the shape the
// gateway gives for a metric it has no samples of.
func statsServer(t *testing.T, replies map[string]string, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != queryPath {
			t.Errorf("stats should be queried at %s, got %s", queryPath, r.URL.Path)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("stats queries should carry the details token, got %q", r.Header.Get("Authorization"))
			return
		}

		query := r.URL.Query().Get("query")
		name := ""
		for _, q := range statQueries {
			if strings.ReplaceAll(q.expr, statsWindowMarker, "["+promWindow(statsWindow())+"]") == query {
				name = q.name
				break
			}
		}
		if name == "" {
			t.Errorf("unexpected stats query %q", query)
			return
		}
		body, ok := replies[name]
		if !ok {
			body = `{"status":"success","data":{"resultType":"vector","result":[]}}`
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	return srv
}

// statsState points a state at a stats server, with the auth header the real
// wiring would carry.
func statsState(srv *httptest.Server) State {
	return State{client: srv.Client(), detailsUrl: srv.URL, detailsHeaders: http.Header{"Authorization": []string{"Bearer tok"}}}
}

func seriesReply(model string, value string) string {
	return `{"status":"success","data":{"resultType":"vector","result":[{"metric":{"model":"` + model +
		`"},"value":[1700000000,"` + value + `"]}]}}`
}

func TestFetchStatsMergesEveryStatPerModel(t *testing.T) {
	srv := statsServer(t, map[string]string{
		"decode_tps": seriesReply("qwen4", "53.7145123887867"),
		"ttft_p50":   seriesReply("qwen4", "2.642857142857143"),
	}, http.StatusOK)
	defer srv.Close()

	s := statsState(srv)
	stats, err := fetchStats(context.Background(), s)
	if err != nil {
		t.Fatalf("stats should fetch, got %v", err)
	}
	if got := stats["qwen4"]["decode_tps"]; got != 53.715 {
		t.Fatalf("decode tok/s should be rounded to milliseconds, got %v", got)
	}
	if got := stats["qwen4"]["ttft_p50"]; got != 2.643 {
		t.Fatalf("first token latency should be rounded to milliseconds, got %v", got)
	}
	if len(stats) != 1 {
		t.Fatalf("every gateway label should be kept for attribution, got %v", stats)
	}
}

func TestFetchStatsSkipsUnusableSamples(t *testing.T) {
	srv := statsServer(t, map[string]string{
		"decode_tps": `{"status":"success","data":{"resultType":"vector","result":[` +
			`{"metric":{"model":"idle"},"value":[1700000000,"NaN"]},` +
			`{"metric":{"model":"inf"},"value":[1700000000,"+Inf"]},` +
			`{"metric":{"job":"gateway"},"value":[1700000000,"12"]}]}}`,
	}, http.StatusOK)
	defer srv.Close()

	s := statsState(srv)
	stats, err := fetchStats(context.Background(), s)
	if err != nil {
		t.Fatalf("stats should fetch, got %v", err)
	}
	if len(stats) != 0 {
		t.Fatalf("NaN, Inf and model-less series should all be dropped, got %v", stats)
	}
}

func TestFetchStatsNamesTheStatThatFailed(t *testing.T) {
	srv := statsServer(t, map[string]string{
		"decode_tps": `forbidden: host not allowed`,
	}, http.StatusForbidden)
	defer srv.Close()

	s := statsState(srv)
	_, err := fetchStats(context.Background(), s)
	if err == nil {
		t.Fatal("a rejected stats query should be an error, not a decode failure")
	}
	if !strings.Contains(err.Error(), "decode_tps") || !strings.Contains(err.Error(), "403") {
		t.Fatalf("the error should name the stat and the status, got %v", err)
	}
}

// TestGetModelsWithDetailsSurvivesARejectedGateway is the startup contract: a
// gateway that answers nothing must not stop the server from listing the
// models the mesh serves.
func TestGetModelsWithDetailsSurvivesARejectedGateway(t *testing.T) {
	mesh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"data":[{"id":"qwen4"}]}`))
	}))
	defer mesh.Close()

	gateway := statsServer(t, map[string]string{
		"decode_tps": `forbidden: host not allowed`,
	}, http.StatusForbidden)
	defer gateway.Close()

	s := State{
		client:         mesh.Client(),
		modelsUrl:      mesh.URL,
		detailsUrl:     gateway.URL,
		detailsHeaders: http.Header{"Authorization": []string{"Bearer tok"}},
	}

	models, err := s.GetModelsWithDetails(context.Background())
	if err != nil {
		t.Fatalf("a rejected gateway should not fail the listing, got %v", err)
	}
	if len(models) != 1 || models[0].ID != "qwen4" {
		t.Fatalf("the models the mesh serves should come back, got %v", models)
	}
	if len(models[0].Stats) != 0 {
		t.Fatalf("a rejected gateway should leave models without stats, got %v", models[0].Stats)
	}
}

func TestResolveLabelPrefersTheExactId(t *testing.T) {
	labels := []string{"qwen25-vl-32b", "qwen4"}
	if got := resolveLabel("qwen4", "", labels); got != "qwen4" {
		t.Fatalf("a label equal to the id should win, got %q", got)
	}
}

func TestResolveLabelMatchesTheGatewayLabelByNameWords(t *testing.T) {
	labels := []string{
		"hf.co/bartowski/Qwen4-35B-A3B-GGUF:IQ4_XS",
		"qwen25-vl-32b",
		"unsloth/gemma-4-12B-it-qat-GGUF:UD-Q4_K_XL",
	}

	if got := resolveLabel("qwen4", "", labels); got != "hf.co/bartowski/Qwen4-35B-A3B-GGUF:IQ4_XS" {
		t.Fatalf("the alias should match the gateway label naming it, got %q", got)
	}
	if got := resolveLabel("qwen25-vl-32b", "", labels); got != "qwen25-vl-32b" {
		t.Fatalf("an exact label should still win over a partial name, got %q", got)
	}
	if got := resolveLabel("", "gemma", labels); got != "unsloth/gemma-4-12B-it-qat-GGUF:UD-Q4_K_XL" {
		t.Fatalf("an alias should match too, got %q", got)
	}
	if got := resolveLabel("Qwen3.5-4B-Q4_K_M", "", labels); got != "" {
		t.Fatalf("a model no label names should get nothing, got %q", got)
	}
}

func TestResolveLabelRefusesAmbiguousMatches(t *testing.T) {
	labels := []string{
		"unsloth/gemma-4-12B-it-qat-GGUF:UD-Q4_K_XL",
		"gguf/gemma-3-4B:Q4_K_M",
	}
	if got := resolveLabel("gemma", "", labels); got != "" {
		t.Fatalf("two labels naming one model cannot be attributed, got %q", got)
	}
}

func TestResolveLabelIgnoresWordsThatCarryNoIdentity(t *testing.T) {
	labels := []string{"hf.co/bartowski/Qwen4-35B-A3B-GGUF:IQ4_XS"}

	if got := resolveLabel("gguf", "", labels); got != "" {
		t.Fatalf("a packaging word should not attribute stats, got %q", got)
	}
	if got := resolveLabel("4b", "", labels); got != "" {
		t.Fatalf("a short word should not attribute stats, got %q", got)
	}
	if got := resolveLabel("", "", labels); got != "" {
		t.Fatalf("a nameless model should get nothing, got %q", got)
	}
}

func TestStatReplyRejectsAFailedQuery(t *testing.T) {
	_, err := statReply([]byte(`{"status":"error","errorType":"bad_data","error":"invalid parameter"}`))
	if err == nil {
		t.Fatal("a failed Prometheus query should not decode as success")
	}
	if !strings.Contains(err.Error(), "invalid parameter") {
		t.Fatalf("the error should carry the query's own message, got %v", err)
	}
}

func TestStatsQueriesCarryTheWindow(t *testing.T) {
	window := promWindow(defaultStatsWindow)
	for _, q := range statQueries {
		query := statsQuery(q.expr, window).Get("query")
		if strings.Contains(query, statsWindowMarker) {
			t.Fatalf("%s left its window placeholder unsubstituted: %s", q.name, query)
		}
		if strings.Contains(q.expr, statsWindowMarker) && !strings.Contains(query, "["+window+"]") {
			t.Fatalf("%s should carry the window inside brackets, got %s", q.name, query)
		}
	}

	decode := statsQuery(statQueries[0].expr, window).Get("query")
	if !strings.Contains(decode, "rate(local_gateway_decode_tokens_total["+window+"])") {
		t.Fatalf("the substituted window must keep its brackets, got %s", decode)
	}
}

func TestStatsWindowDefaultsToTheLongLookback(t *testing.T) {
	if statsWindow() != defaultStatsWindow {
		t.Fatalf("the default window should be %v, got %v", defaultStatsWindow, statsWindow())
	}
	t.Setenv(LOCAL_LLM_STATS_WINDOW, "2h")
	if statsWindow() != 2*time.Hour {
		t.Fatalf("the env window should win, got %v", statsWindow())
	}
	t.Setenv(LOCAL_LLM_STATS_WINDOW, "nonsense")
	if statsWindow() != defaultStatsWindow {
		t.Fatalf("an unparsable window should fall back to the default, got %v", statsWindow())
	}
}

func TestPromWindowRendersWholeDays(t *testing.T) {
	if got := promWindow(24 * time.Hour); got != "1d" {
		t.Fatalf("a whole day should render as a day count, got %q", got)
	}
	if got := promWindow(2 * time.Hour); got != "2h0m0s" {
		t.Fatalf("a partial day should stay a Go duration, got %q", got)
	}
}

func TestModelLineRendersStats(t *testing.T) {
	m := Model{
		ID:    "hf.co/bartowski/Qwen4-35B-A3B-GGUF:IQ4_XS",
		Stats: map[string]any{"ttft_p50": 2.643, "decode_tps": 53.715},
	}
	want := "- hf.co/bartowski/Qwen4-35B-A3B-GGUF:IQ4_XS (decode_tps: 53.715, ttft_p50: 2.643)"
	if got := modelLine(m); got != want {
		t.Fatalf("stats should render in sorted key order, got %q", got)
	}
}

func TestModelLineKeepsTheAliasBeforeStats(t *testing.T) {
	m := Model{ID: "qwen4", Alias: "fast", Stats: map[string]any{"decode_tps": 38.5}}
	want := "- qwen4 (alias: fast, decode_tps: 38.5)"
	if got := modelLine(m); got != want {
		t.Fatalf("the alias should still render alongside stats, got %q", got)
	}
}

func TestModelLineStaysBareWithoutStats(t *testing.T) {
	if got := modelLine(Model{ID: "mesh"}); got != "- mesh" {
		t.Fatalf("a model with no stats should render as just its id, got %q", got)
	}
}

func TestStatNoteAvoidsScientificNotation(t *testing.T) {
	m := Model{ID: "qwen4", Stats: map[string]any{"requests_per_min": 1234567.0}}
	want := "- qwen4 (requests_per_min: 1234567)"
	if got := modelLine(m); got != want {
		t.Fatalf("a large rate should render as plain digits, got %q", got)
	}
}
