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
	"github.com/william-dafriend/local-mcp/internal/pkg/settings"
)

// State carries the mesh client, the model cache, the model fetcher, and the
// resolved mesh endpoint.
type State struct {
	client         *http.Client
	cache          modelsCache
	modelsUrl      string
	detailsUrl     string
	detailsHeaders http.Header
	delegateUrl    string
}

// NewState builds the tools state: an HTTP client bounded by meshTimeout, an
// empty model cache, the real model fetcher, and the mesh endpoint resolved
// once from LOCAL_LLM_BASE_URL.
func NewState(client *http.Client) State {
	return State{
		client:         client,
		modelsUrl:      modelsUrl(),
		detailsUrl:     detailsUrl(),
		detailsHeaders: detailsHeader(),
		delegateUrl:    delegateUrl(),
	}
}

type delegate struct {
	Model           string   `json:"model"`
	Prompt          string   `json:"prompt"`
	System          *string  `json:"system,omitempty"`
	MaxTokens       *int     `json:"max_tokens,omitempty"`
	Temperature     *float64 `json:"temperature,omitempty"`
	ReasoningEffort *string  `json:"reasoning_effort"`
	Files           []string `json:"files"`
}

type payload struct {
	Model           string           `json:"model"`
	Messages        []map[string]any `json:"messages"`
	MaxTokens       int              `json:"max_tokens"`
	Temperature     float64          `json:"temperature"`
	ReasoningEffort string           `json:"reasoning_effort"`
	Stream          bool             `json:"stream"`
}

type response struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	ReasoningContent *string `json:"reasoning_content,omitempty"`
	Reasoning        *string `json:"reasoning,omitempty"`
	Usage            struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

func (r response) Text() string {
	if len(r.Choices) == 0 {
		return ""
	}
	return r.Choices[0].Message.Content
}

func (r response) Footer(fileBytes int64, elapsed time.Duration) string {
	promptTokens := "?"
	completionTokens := "?"
	if r.Usage.PromptTokens > 0 {
		promptTokens = fmt.Sprint(r.Usage.PromptTokens)
	}
	if r.Usage.CompletionTokens > 0 {
		completionTokens = fmt.Sprint(r.Usage.CompletionTokens)
	}
	extra := ""
	if fileBytes > 0 {
		extra = fmt.Sprintf(" | %v file bytes sent", fileBytes)
	}
	return fmt.Sprintf("[%v | %v prompt + %v completion tokens | %.1fs%s]", r.Model, promptTokens, completionTokens, elapsed.Seconds(), extra)
}

// Delegate hands a bounded, self-contained task to a model on the mesh and
// returns the model's answer as a single text block.
func (s State) Delegate(ctx context.Context, arguments json.RawMessage) ([]server.Content, error) {
	content, err := request.Post(ctx, s.client, s.delegateUrl, arguments, encodeDelegate, settings.MAXSIZE, decodeDelegate)
	if err != nil {
		return nil, err
	}
	del, _ := delegateStruct(arguments)
	var resp response
	err = json.Unmarshal([]byte(content[0].Text), &resp)
	if err != nil {
		return nil, err
	}

	text := strings.TrimSpace(resp.Text())

	_, n, err := fileText(del)
	footer := ""
	if n > 0 {
		footer = "\n\n" + resp.Footer(n, 0)
	}
	text += footer

	if text == "" && ((resp.ReasoningContent != nil && *resp.ReasoningContent != "") || (resp.Reasoning != nil && *resp.Reasoning != "")) {
		return nil, fmt.Errorf(
			"%v spent all %v max_tokens on reasoning and wrote no answer. Raise max_tokens or lower reasoning_effort.",
			del.Model,
			effectiveMaxTokens(del),
		)
	}
	return []server.Content{{Type: "text", Text: text}}, nil
}

func delegateStruct(arguments json.RawMessage) (delegate, error) {
	var del delegate
	err := json.Unmarshal(arguments, &del)
	if err != nil {
		return delegate{}, err
	}
	return del, nil
}

func encodeDelegate(arguments json.RawMessage) ([]byte, error) {
	req, err := delegateStruct(arguments)
	if err != nil {
		return nil, err
	}

	p, err := delegatePayload(req)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func delegatePayload(del delegate) (payload, error) {
	prompt := del.Prompt
	messages := []map[string]any{}

	if del.System != nil && *del.System != "" {
		message := map[string]any{
			"role":    "system",
			"content": *del.System,
		}
		messages = append(messages, message)
	}
	maxTokens := effectiveMaxTokens(del)

	temperature := 0.2
	if del.Temperature != nil && *del.Temperature != 0 {
		temperature = *del.Temperature
	}

	reasoningEffort := "none"
	if del.ReasoningEffort != nil && *del.ReasoningEffort != "" {
		reasoningEffort = *del.ReasoningEffort
	}

	text, _, err := fileText(del)
	if err != nil {
		return payload{}, fmt.Errorf("reading files for delegate: %w", err)
	}
	if text != "" {
		text = "\n\n" + text
	}

	messages = append(messages, map[string]any{
		"role":    "user",
		"content": prompt + text,
	})

	return payload{
		Model:           del.Model,
		Messages:        messages,
		MaxTokens:       maxTokens,
		Temperature:     temperature,
		ReasoningEffort: reasoningEffort,
		Stream:          false,
	}, nil
}

// effectiveMaxTokens is the token ceiling the mesh actually receives for this
// request: the caller's value when set, otherwise the default.
func effectiveMaxTokens(del delegate) int {
	if del.MaxTokens != nil && *del.MaxTokens != 0 {
		return *del.MaxTokens
	}
	return 1024
}

// TODO: cache on delegate
func fileText(del delegate) (string, int64, error) {
	if len(del.Files) > 0 {
		fileText, n, err := readFiles(del.Files)
		if err != nil {
			return "", 0, err
		}
		return fileText, n, nil
	}
	return "", 0, nil
}

func decodeDelegate(data []byte) ([]server.Content, error) {
	var resp response
	err := json.Unmarshal(data, &resp)
	if err != nil {
		return nil, err
	}

	return []server.Content{
		{Type: "text",
			Text: string(data),
		}}, nil
}

// ListModels answers the list_models tool with the models the mesh serves.
// The model cache lives on this State: the tool handler closure holds the one
// *State the server uses, so every call shares its cache for the server's
// lifetime and refreshes it only when the held list is older than the TTL.
func (s *State) ListModels(ctx context.Context, arguments json.RawMessage) ([]server.Content, error) {
	models, _ := s.Models(ctx)
	return modelsToContent(models), nil
}

func (s *State) Models(ctx context.Context) ([]Model, error) {
	if !freshCache(s.cache, time.Now()) {
		models, err := s.GetModelsWithDetails(ctx)
		if err != nil {
			return nil, err
		}
		s.cache = nextCache(models, time.Now())
	}
	return s.cache.models, nil
}

// WithModels returns a copy of the state whose model cache holds models as of
// now, so startup can warm the cache before the first list_models call.
func (s State) WithModels(models []Model) State {
	s.cache = nextCache(models, time.Now())
	return s
}

// GetModelsWithDetails fetches the models the mesh serves and merges their
// runtime stats into each one. Stats are enrichment, not a requirement: a
// gateway that cannot answer leaves the models without stats rather than
// failing the call, so startup and list_models still report what the mesh
// serves when the gateway is unreachable.
func (s State) GetModelsWithDetails(ctx context.Context) ([]Model, error) {
	models, err := fetchModels(ctx, s.client, s.modelsUrl)
	if err != nil {
		return nil, err
	}

	stats, _ := fetchStats(ctx, s)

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
