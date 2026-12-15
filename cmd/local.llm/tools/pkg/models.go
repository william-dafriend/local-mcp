package pkg

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/william-dafriend/local-mcp/internal/pkg/request"
)

const (
	// LOCAL_LLM_BASE_URL is the env var naming the local mesh OpenAI-compatible endpoint.
	LOCAL_LLM_BASE_URL = "LOCAL_LLM_BASE_URL"
	// LOCAL_LLM_KANE_URL is the env var naming the iPhone (kane) endpoint on olympus's tailnet.
	LOCAL_LLM_KANE_URL = "LOCAL_LLM_KANE_URL"
)

// fetchModels reads the models the mesh serves: a GET on the listing URL,
// returning the OpenAI-shaped reply. Only ids come back from here; the callers
// that need stats and aliases fill them in.
func fetchModels(ctx context.Context, client *http.Client, url string) ([]Model, error) {
	models, err := request.Get(ctx, client, url, nil, 1<<20, modelsReply, nil)
	if err != nil {
		return nil, fmt.Errorf("fetching model details from %s: %w", url, err)
	}
	return models, nil
}

// servedModel is one entry of the listing reply: an OpenAI model object, of
// which the id is the only field this server reads.
type servedModel struct {
	ID string `json:"id"`
}

// modelsReply decodes the listing reply, {"data": [{"id": ...}]}, into the
// models it names, in the order the mesh served them.
func modelsReply(data []byte) ([]Model, error) {
	var reply struct {
		Data []servedModel `json:"data"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, err
	}

	models := make([]Model, len(reply.Data))
	for i, served := range reply.Data {
		models[i] = Model{ID: served.ID}
	}
	return models, nil
}

var standingModels = []Model{
	{ID: "auto"},
	{ID: "qwen4"},
	{ID: "coder"},
	{ID: "fast"},
	{ID: "gemma"},
	{ID: "kane"},
}

func WithDefaultModels(models []Model) []Model {
	defaults := make([]Model, 0, len(standingModels)+len(models))
	defaults = append(defaults, standingModels...)
	for _, m := range models {
		if !isStandingModel(m.ID) {
			defaults = append(defaults, m)
		}
	}
	return defaults
}

func isStandingModel(id string) bool {
	for _, m := range standingModels {
		if m.ID == id {
			return true
		}
	}
	return false
}

func WithAliases(models []Model) []Model {
	// IMPL: sort by Model.Stats
	// fast, medium, slow
	//
	return nil
}

// Speed classes a model can carry, named by how fast it decodes.
const (
	speedFast   = "fast"
	speedMedium = "medium"
	speedSlow   = "slow"
)

// Provisional decode-speed breakpoints in tokens per second, separating the
// speed classes. They are placeholders until real stats settle them.
const (
	speedFastMinDecodeTps   = 40.0
	speedMediumMinDecodeTps = 15.0
)

// speedLabel classifies a model by its decode throughput: fast, medium, or
// slow. A model with no usable decode stat is unclassified, reported as "",
// because there is nothing to judge it by.
func speedLabel(model Model) string {
	decode, ok := statFloat(model.Stats, "decode_tps")
	if !ok {
		return ""
	}
	switch {
	case decode >= speedFastMinDecodeTps:
		return speedFast
	case decode >= speedMediumMinDecodeTps:
		return speedMedium
	default:
		return speedSlow
	}
}

// statFloat reads one stat as a number: stats reach a model as the float64
// values Prometheus samples were rounded to, so anything else is not a stat.
func statFloat(stats map[string]any, name string) (float64, bool) {
	value, ok := stats[name].(float64)
	return value, ok
}

func filterBy(models []Model, filter func(Model) bool) []Model {
	var filtered []Model
	for _, model := range models {
		if filter(model) {
			filtered = append(filtered, model)
		}
	}
	return filtered
}
