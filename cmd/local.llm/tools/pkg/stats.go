package pkg

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/william-dafriend/local-mcp/internal/pkg/request"
)

// statsMaxBytes bounds one stats reply.
const statsMaxBytes = 1 << 20

// statsWindowMarker is the placeholder a stats expression carries where its
// lookback window goes, brackets included, so the expressions stay readable
// literals and the substitution cannot drop them.
const statsWindowMarker = "[WINDOW]"

// statQueries are the gateway metrics list_models reports for each served
// model, every one a PromQL expression over the local_gateway_* counters and
// histograms the gateway exports. Grouping by the model label is what turns a
// query into per-model stats; the window placeholder stands for the lookback
// statsWindow resolves to.
var statQueries = []struct {
	name string
	expr string
}{
	{
		name: "decode_tps",
		expr: "sum by (model) (rate(local_gateway_decode_tokens_total" + statsWindowMarker + ") / rate(local_gateway_decode_seconds_total" + statsWindowMarker + "))",
	},
	{
		name: "prefill_tps",
		expr: "sum by (model) (rate(local_gateway_prefill_tokens_total" + statsWindowMarker + ") / rate(local_gateway_prefill_seconds_total" + statsWindowMarker + "))",
	},
	{
		name: "ttft_p50",
		expr: "histogram_quantile(0.5, sum by (le, model) (rate(local_gateway_ttft_seconds_bucket" + statsWindowMarker + ")))",
	},
	{
		name: "ttft_p95",
		expr: "histogram_quantile(0.95, sum by (le, model) (rate(local_gateway_ttft_seconds_bucket" + statsWindowMarker + ")))",
	},
	{
		name: "cache_hit",
		expr: "sum by (model) (rate(local_gateway_cached_tokens_total" + statsWindowMarker + ") / rate(local_gateway_prompt_tokens_total" + statsWindowMarker + "))",
	},
	{
		name: "requests_per_min",
		expr: "sum by (model) (rate(local_gateway_requests_total" + statsWindowMarker + ")) * 60",
	},
}

// fetchStats returns the gateway stats keyed by the gateway's own model label:
// one query per stat, each grouped by that label, so a list of models costs one
// round trip per stat instead of one per model. The labels need not equal the
// ids the mesh serves, so nothing is filtered here; resolveLabel attributes
// them to models afterwards.
func fetchStats(ctx context.Context, s State) (map[string]map[string]any, error) {
	window := promWindow(statsWindow())
	stats := map[string]map[string]any{}

	for _, q := range statQueries {
		values, err := request.Get(ctx, s.client, s.detailsUrl+queryPath, statsQuery(q.expr, window), statsMaxBytes, statReply, s.detailsHeaders)
		if err != nil {
			return nil, fmt.Errorf("fetching %s stats from %s: %w", q.name, s.detailsUrl+queryPath, err)
		}
		for label, value := range values {
			if stats[label] == nil {
				stats[label] = map[string]any{}
			}
			stats[label][q.name] = value
		}
	}

	return stats, nil
}

// matchStopwords are name words that say nothing about which model a series
// belongs to: packaging and quantization words appear on every side of the
// naming schemes, so matching on them would attribute stats to the wrong model.
var matchStopwords = map[string]bool{
	"gguf": true, "qat": true, "mlx": true, "awq": true, "gptq": true,
	"bf16": true, "fp16": true, "lora": true,
}

// minMatchWordLen is the shortest name word matched on: shorter words ("4b",
// "k", "m") collide across unrelated models.
const minMatchWordLen = 3

// nameWords splits a model name into the words worth matching a gateway label
// on: lowercase, split on everything that is not a letter or digit.
func nameWords(name string) map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !('a' <= r && r <= 'z') && !('0' <= r && r <= '9')
	}) {
		if len(word) >= minMatchWordLen && !matchStopwords[word] {
			words[word] = true
		}
	}
	return words
}

// labelNames reports whether a gateway label carries any of the model's words.
func labelNames(words map[string]bool, label string) bool {
	for word := range nameWords(label) {
		if words[word] {
			return true
		}
	}
	return false
}

// resolveLabel picks which gateway label a model's stats come from: the label
// equal to the model id, else the one label naming it through the id or its
// alias. Several labels naming one model means the stats cannot be attributed,
// so the model gets none rather than numbers that may belong to another model.
func resolveLabel(id string, alias string, labels []string) string {
	for _, label := range labels {
		if label == id {
			return label
		}
	}

	words := nameWords(id)
	for word := range nameWords(alias) {
		words[word] = true
	}
	if len(words) == 0 {
		return ""
	}

	match := ""
	for _, label := range labels {
		if !labelNames(words, label) {
			continue
		}
		if match != "" && match != label {
			return ""
		}
		match = label
	}
	return match
}

// statsQuery carries one expression as the query parameter of a Prometheus
// instant query, with the window substituted into its placeholder.
func statsQuery(expr, window string) url.Values {
	return url.Values{"query": []string{strings.ReplaceAll(expr, statsWindowMarker, "["+window+"]")}}
}

// promReply is the Prometheus instant-query envelope: a status, the error text
// a failed query carries, and the result series.
type promReply struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// statReply decodes one instant query into per-model values: the model label
// keys each series, and its sample becomes a rounded number. Series without a
// model label, and samples Prometheus could not compute (NaN, Inf), are
// dropped rather than reported.
func statReply(data []byte) (map[string]float64, error) {
	var reply promReply
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, err
	}
	if reply.Status != "success" {
		return nil, fmt.Errorf("prometheus query returned status %q: %s", reply.Status, reply.Error)
	}

	values := make(map[string]float64, len(reply.Data.Result))
	for _, result := range reply.Data.Result {
		id := result.Metric["model"]
		if id == "" {
			continue
		}
		value, ok := statSample(result.Value)
		if !ok {
			continue
		}
		values[id] = roundStat(value)
	}
	return values, nil
}

// statSample reads the sample of one Prometheus result and reports whether it
// is a usable number. Prometheus writes samples as strings.
func statSample(value []any) (float64, bool) {
	if len(value) < 2 {
		return 0, false
	}

	switch sample := value[1].(type) {
	case float64:
		return sample, usable(sample)
	case string:
		parsed, err := strconv.ParseFloat(sample, 64)
		if err != nil {
			return 0, false
		}
		return parsed, usable(parsed)
	}

	return 0, false
}

// usable reports whether a value is a number worth reporting.
func usable(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// roundStat trims a stat to milliseconds of precision, so a rate renders as a
// readable figure instead of a long float.
func roundStat(v float64) float64 {
	return math.Round(v*1000) / 1000
}
