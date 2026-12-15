package server

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/william-dafriend/local-mcp/internal/pkg/prometheus"
)

// ServerInfo identifies this server to clients.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// State is the immutable server state threaded through request handling.
// The tools/list payload is marshaled once at construction so serving never
// rebuilds it.
type State struct {
	serverInfo    ServerInfo
	instructions  string
	tools         Toolset
	toolsListJSON []byte
	initialized   bool
	now           func() time.Time
	labels        prometheus.Labels
}

// NewState builds the initial server state. It returns an error if a tool
// input schema cannot be marshaled to JSON.
func NewState(info ServerInfo, instructions string, tools Toolset) (State, error) {
	payload, err := json.Marshal(map[string]any{"tools": tools.List()})
	if err != nil {
		return State{}, fmt.Errorf("marshal tools list: %w", err)
	}

	return State{
		serverInfo:    info,
		instructions:  instructions,
		tools:         tools,
		toolsListJSON: payload,
		now:           time.Now,
		labels:        labels(info),
	}, nil
}

func labels(info ServerInfo) prometheus.Labels {
	labels := make(prometheus.Labels, 2)
	labels["name"] = info.Name
	labels["version"] = info.Version
	return labels
}

// WithInitialized returns a copy of the state marked initialized.
func (s State) WithInitialized() State {
	updated := s
	updated.initialized = true
	return updated
}

// Initialized reports whether the initialize handshake completed.
func (s State) Initialized() bool {
	return s.initialized
}

// elapsed returns the duration since start, measured with the state clock
// rather than wall time, so a test that injects a clock controls both the
// start and the resulting latency.
func (s State) elapsed(start time.Time) time.Duration {
	return s.now().Sub(start)
}
