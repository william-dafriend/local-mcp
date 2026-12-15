package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/william-dafriend/local-mcp/cmd/local.llm/tools/pkg"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

// Delegate defines the delegate tool: hand a bounded, self-contained task to a
// local model on the home mesh to save Claude usage.
func Delegate(models []pkg.Model, handler server.ToolHandler) server.Tool {
	return server.Tool{
		Name:        "delegate",
		Title:       "Delegate",
		Description: templateDelegateDescription(models),
		InputSchema: generateDelegateSchema(modelsSchema(models)),
		Handler:     handler,
	}
}

// delegateTemplate is the delegate description with a slot for the models
// the mesh serves.
const delegateTemplate = "Hand a bounded, self-contained task to a local model on the home mesh to save Claude usage. " +
	"Good for: summarize/extract/classify/reformat text you supply, boilerplate, first-pass code for a " +
	"well-specified function, bulk per-item jobs. " +
	"Not for: judgment, multi-step reasoning, secrets, or large context. " +
	"Pass file paths in `files` instead of pasting content: the local model reads text Claude never loads. " +
	"Prefill is slow, so long inputs mean long waits (400 KB per file, 1 MB total). " +
	"Always review the output; it can be wrong. %s" +
	"kane: a 4B model on the iPhone wired to olympus (~10 tok/s, ~18,000 input characters at most), " +
	"for low-effort work that is not time-sensitive: one-line rewrites, yes/no classification, short extraction, " +
	"renaming. It is weak at reasoning and facts, and it takes one request at a time. " +
	"Prompting kane: write the instruction in short, complete sentences with no abbreviations " +
	"(clipped 'caveman' instructions made it break rules); put the key rule in the main clause as a " +
	"positive filter and give each prohibition its own sentence; task data can be bullet points; always " +
	"ask for brief output in an explicit format (e.g. 'One line per item: owner | task. No preamble.'); " +
	"set max_tokens to fit the task (about 5 to classify, 60 for a one-line summary, 100 for a list), " +
	"because writing the answer is what takes the time; check rules in code where you can."

// defaultModelsSection names the mesh's standing models when none are supplied.
const defaultModelsSection = "Models: auto (default: fast when zeus is up, else the mesh picks: Gemma when the input fits its 8k window, " +
	"else Qwen4), qwen4 (most capable, ~38 tok/s), coder (same Qwen4; olympus serves only Qwen4), " +
	"fast (gpt-oss:20b, zeus in ai-mode only), gemma, or a full model id. "

func templateDelegateDescription(models []pkg.Model) string {
	return fmt.Sprintf(delegateTemplate, modelsSection(models))
}

// modelsSection renders the models slot: served models with details, or the
// standing list when none are given.
func modelsSection(models []pkg.Model) string {
	if len(models) == 0 {
		return defaultModelsSection
	}
	lines := make([]string, len(models))
	for i, m := range models {
		line := "- " + m.ID
		if len(m.Stats) > 0 {
			line += " (" + statsSection(m.Stats) + ")"
		}
		lines[i] = line
	}
	return "Models the mesh serves:\n" + strings.Join(lines, "\n") + " "
}

func statsSection(stats map[string]any) string {
	keys := make([]string, 0, len(stats))
	for k := range stats {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s: %v", k, stats[k])
	}
	return strings.Join(parts, ", ")
}

func generateDelegateSchema(modelList string) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"prompt": map[string]any{
				"type":        "string",
				"description": "Self-contained task. Input that lives in a file goes in `files`, not here.",
			},
			"files": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "string"},
				"description": "Absolute or ~ paths of text files the server reads and appends to the prompt.",
			},
			"model": map[string]any{
				"type":        "string",
				"default":     "auto",
				"description": "Alias (" + modelList + ") or full model id.",
			},
			"system": map[string]any{
				"type":        "string",
				"description": "Optional system prompt.",
			},
			"max_tokens": map[string]any{
				"type":    "integer",
				"default": 1024,
			},
			"reasoning_effort": map[string]any{
				"type":        "string",
				"enum":        []string{"none", "low", "medium", "high"},
				"default":     "none",
				"description": "How long the model thinks before answering. Thinking counts against max_tokens, so raise both together.",
			},
			"temperature": map[string]any{
				"type":    "number",
				"default": 0.2,
			},
		},
		"required":             []string{"prompt"},
		"additionalProperties": false,
	}
}

// modelsSchema renders the model list for the model property's description:
// the standing aliases when no models are given, else the served model ids.
func modelsSchema(models []pkg.Model) string {
	defaulted := pkg.WithDefaultModels(models)
	ids := make([]string, len(defaulted))
	for i, m := range defaulted {
		ids[i] = m.ID
	}
	return strings.Join(ids, ", ")
}

// notImplemented is a placeholder handler so the tool metadata is complete while
// the actual tool work is still to be built.
func notImplemented(name string) server.ToolHandler {
	return func(_ context.Context, _ json.RawMessage) ([]server.Content, error) {
		return nil, fmt.Errorf("%s is not implemented", name)
	}
}
