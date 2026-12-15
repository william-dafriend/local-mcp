package metrics

import (
	"context"
	"encoding/json"
	"github.com/william-dafriend/local-mcp/internal/pkg/request"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
	"net/http"
	"strings"
)

type State struct {
	Url     string
	MaxSize int64
	Client  *http.Client
}

func (s *State) Get(ctx context.Context, input json.RawMessage) ([]server.Content, error) {
	lines, err := s.data(ctx, input)
	if err != nil {
		return nil, err
	}

	return content(lines), nil
}

func (s *State) data(ctx context.Context, input json.RawMessage) ([]string, error) {
	var params params
	err := json.Unmarshal(input, &params)
	if err != nil {
		return nil, err
	}

	data, err := request.Get(ctx, s.Client, s.Url, nil, s.MaxSize, parse, nil)
	if err != nil {
		return nil, err
	}

	return filter(data, params.Filter, params.Limited)
}

func parse(data []byte) ([]string, error) {
	if len(data) == 0 {
		return nil, nil
	}
	return strings.Split(string(data), "\n"), nil
}

func filter(data []string, filter func(string) bool, limited func(uint) bool) ([]string, error) {
	var lines []string
	var count uint = 0
	for _, line := range data {
		if limited(count) {
			break
		}
		line = strings.TrimSuffix(line, "\n")
		if len(line) == 0 || strings.HasPrefix(line, "#") || !filter(line) {
			continue
		}
		lines = append(lines, line) // allocate only the kept lines
		count++
	}

	return lines, nil
}

func content(lines []string) []server.Content {
	content := make([]server.Content, len(lines))
	for i := range lines {
		content[i] = server.Content{
			Type: "text",
			Text: lines[i],
		}
	}

	return content
}
