package pkg

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	LOCAL_LLM_MESH_URL      = "LOCAL_LLM_MESH_URL"
	LOCAL_LLM_DETAILS_URL   = "LOCAL_LLM_DETAILS_URL"
	LOCAL_LLM_DETAILS_TOKEN = "LOCAL_LLM_DETAILS_TOKEN"
	LOCAL_LLM_STATS_WINDOW  = "LOCAL_LLM_STATS_WINDOW"
	modelsPath              = "/models"
	delegatePath            = "/chat/completions"
	queryPath               = "/query"
	defaultStatsWindow      = 24 * time.Hour
	statsWindowMaxDays      = 30
)

func meshUrl() string {
	return os.Getenv(LOCAL_LLM_BASE_URL)
}

// modelsUrl builds the mesh-llm URL that serves model details.
func modelsUrl() string {
	return strings.TrimSuffix(meshUrl(), "/") + modelsPath
}

func delegateUrl() string {
	return strings.TrimSuffix(meshUrl(), "/") + delegatePath
}

// detailsUrl is the base of the Prometheus-compatible metrics API the stats
// queries run against: a Grafana datasource proxy or a Prometheus server.
// fetchStats appends queryPath to it.
func detailsUrl() string {
	return strings.TrimSuffix(os.Getenv(LOCAL_LLM_DETAILS_URL), "/")
}

// statsWindow is the lookback the stats queries average over. It is a rate
// window rather than a live gauge, so a tok/s figure describes a model's
// throughput over a stretch of time instead of one request's speed; the
// default is long enough for an idle gateway to still have samples to rate.
// LOCAL_LLM_STATS_WINDOW overrides it with a Go duration such as "2h".
func statsWindow() time.Duration {
	raw := strings.TrimSpace(os.Getenv(LOCAL_LLM_STATS_WINDOW))
	if raw == "" {
		return defaultStatsWindow
	}

	window, err := time.ParseDuration(raw)
	if err != nil || window <= 0 || window > statsWindowMaxDays*24*time.Hour {
		return defaultStatsWindow
	}
	return window
}

// promWindow renders a duration the way Prometheus wants its lookback window:
// whole days as a day count, everything else as Go's own duration string,
// which Prometheus parses.
func promWindow(d time.Duration) string {
	if d%(24*time.Hour) == 0 {
		return fmt.Sprintf("%dd", d/(24*time.Hour))
	}
	return d.String()
}

func detailsHeader() http.Header {
	token := os.Getenv(LOCAL_LLM_DETAILS_TOKEN)
	header := http.Header{}
	header.Add("Authorization", fmt.Sprintf("Bearer %v", token))
	return header
}
