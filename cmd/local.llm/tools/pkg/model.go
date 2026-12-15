package pkg

import (
	"maps"
)

// Model is one model the local mesh serves, with its details.
type Model struct {
	ID    string         `json:"id"`
	Alias string         `json:"alias"`
	Stats map[string]any `json:"stats"`
}

// WithStats returns a copy of the model with current merged into its stats:
// the model's own stats win for keys both hold, and current fills the gaps.
func (m Model) WithStats(current map[string]any) Model {
	stats := make(map[string]any, len(m.Stats)+len(current))

	maps.Copy(stats, m.Stats)
	for k, v := range current {
		_, ok := stats[k]
		if !ok {
			stats[k] = v
		}
	}

	m.Stats = stats
	return m
}
