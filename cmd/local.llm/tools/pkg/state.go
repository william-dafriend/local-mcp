package pkg

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/william-dafriend/local-mcp/internal/pkg/request"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

// State carries the mesh client, the model cache, the model fetcher, and the
// resolved mesh endpoint.
type State struct {
	client         *http.Client
	cache          modelsCache
	modelsUrl      string
	detailsUrl     string
	detailsHeaders http.Header
}

// NewState builds the tools state: an HTTP client bounded by meshTimeout, an
// empty model cache, the real model fetcher, and the mesh endpoint resolved
// once from LOCAL_LLM_BASE_URL.
func NewState() State {
	return State{
		client:         request.Client(),
		modelsUrl:      modelsUrl(),
		detailsUrl:     detailsUrl(),
		detailsHeaders: detailsHeader(),
	}
}

func (s State) Delegate(ctx context.Context, arguments json.RawMessage) ([]server.Content, error) {
	return nil, nil
}

func (s *State) ListModels(ctx context.Context, arguments json.RawMessage) ([]server.Content, error) {
	if !freshCache(s.cache, time.Now()) {
		models, err := s.GetModelsWithDetails(ctx)
		if err != nil {
			return nil, err
		}
		s.cache = s.WithCache(nextCache(models, time.Now())).cache
		// mark cache as fresh
	}
	// TODO: how to thread state properly
	return modelsToContent(s.cache.models), nil
}

func (s State) GetModelsWithDetails(ctx context.Context) ([]Model, error) {
	models, err := fetchModels(ctx, s.client, s.modelsUrl)
	if err != nil {
		return nil, err
	}

	stats, err := fetchStats(ctx, s)
	if err != nil {
		return nil, err
	}

	models, err = withStats(models, stats)
	if err != nil {
		return nil, err
	}
	models = withSpeeds(models)
	return models, nil
}

func withSpeeds(models []Model) []Model {
	speeds := make([]Model, len(models))
	for i, model := range models {
		m := model
		m.Alias = speedLabel(model)
		speeds[i] = m
	}
	return speeds
}

func statsAsLabels(stats map[string]map[string]any) []string {
	labels := make([]string, 0, len(stats))
	for label := range stats {
		labels = append(labels, label)
	}
	return labels
}

func withStats(models []Model, stats map[string]map[string]any) ([]Model, error) {
	labels := statsAsLabels(stats)
	detailed := make([]Model, len(models))
	for i, m := range models {
		detailed[i] = m.WithStats(stats[resolveLabel(m.ID, m.Alias, labels)])
	}
	return detailed, nil
}

// noModelsText answers the listing when the mesh serves nothing.
const noModelsText = "The mesh is up but serves no models."

// autoPreference lists the ids auto routing tries, in order. "mesh" is the
// mesh's own routing rather than a served id, so only the zeus model can win.
var autoPreference = []string{"gpt-oss:20b", "mesh"}

// modelsToContent renders the served models as the tool reply: one text item
// holding every line, naming the aliases ask_local accepts when they are known.
func modelsToContent(models []Model) []server.Content {
	return []server.Content{{Type: "text", Text: modelsText(models)}}
}

// modelsText joins one line per served model with the line naming the preferred
// model, in the order the mesh served them.
func modelsText(models []Model) string {
	if len(models) == 0 {
		return noModelsText
	}
	lines := make([]string, 0, len(models)+1)
	for _, m := range models {
		lines = append(lines, modelLine(m))
	}
	lines = append(lines, "- auto: "+autoLine(models))
	return strings.Join(lines, "\n")
}

// autoLine names the preferred model the mesh serves, or says that none is.
func autoLine(models []Model) string {
	if auto := resolveAuto(models); auto != "" {
		return "currently " + auto
	}
	return "no preferred model is served"
}

// resolveAuto returns the first preferred id the mesh serves, or "" when it
// serves none of them.
func resolveAuto(models []Model) string {
	for _, id := range autoPreference {
		for _, m := range models {
			if m.ID == id {
				return id
			}
		}
	}
	return ""
}

// modelLine renders one served model: its id, plus its aliases when they are
// set and its stats when they are known.
func modelLine(m Model) string {
	notes := make([]string, 0, len(m.Stats)+1)
	if m.Alias != "" {
		notes = append(notes, "alias: "+m.Alias)
	}
	notes = append(notes, statNotes(m.Stats)...)

	if len(notes) == 0 {
		return "- " + m.ID
	}
	return "- " + m.ID + " (" + strings.Join(notes, ", ") + ")"
}

// statNotes renders a model's stats as "key: value" notes in sorted key order,
// so a model reads the same way every time it is listed.
func statNotes(stats map[string]any) []string {
	if len(stats) == 0 {
		return nil
	}

	keys := make([]string, 0, len(stats))
	for key := range stats {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	notes := make([]string, len(keys))
	for i, key := range keys {
		notes[i] = statNote(key, stats[key])
	}
	return notes
}

// statNote renders one stat, keeping a rounded float's decimals instead of
// letting a generic value render drift into scientific notation.
func statNote(key string, value any) string {
	if f, ok := value.(float64); ok {
		return key + ": " + strconv.FormatFloat(f, 'f', -1, 64)
	}
	return key + ": " + fmt.Sprintf("%v", value)
}
