package tools

import (
	"testing"

	"github.com/william-dafriend/local-mcp/cmd/local.llm/tools/pkg"
)

func TestModelsSection(t *testing.T) {
	if got := modelsSection(nil); got != defaultModelsSection {
		t.Fatalf("empty models should fall back to the default section, got %q", got)
	}
	models := []pkg.Model{
		{ID: "qwen4", Stats: map[string]any{"arch": "amd64", "ctx": "8192"}},
		{ID: "kane", Stats: map[string]any{"speed": "~10 tok/s"}},
	}
	want := "Models the mesh serves:\n" +
		"- qwen4 (arch: amd64, ctx: 8192)\n" +
		"- kane (speed: ~10 tok/s) "
	if got := modelsSection(models); got != want {
		t.Fatalf("expected deterministic rendering, got %q", got)
	}
}

func TestModelsSchema(t *testing.T) {
	if got := modelsSchema(nil); got != "auto, qwen4, coder, fast, gemma, kane" {
		t.Fatalf("no models should list the standing aliases, got %q", got)
	}
	models := []pkg.Model{{ID: "qwen4"}, {ID: "coder"}}
	if got := modelsSchema(models); got != "auto, qwen4, coder, fast, gemma, kane" {
		t.Fatalf("served ids already standing must not repeat, got %q", got)
	}
	served := []pkg.Model{{ID: "gpt-oss:20b"}}
	if got := modelsSchema(served); got != "auto, qwen4, coder, fast, gemma, kane, gpt-oss:20b" {
		t.Fatalf("served ids beyond the standing aliases should follow them, got %q", got)
	}
}
