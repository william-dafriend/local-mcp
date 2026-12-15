package pkg

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/william-dafriend/local-mcp/internal/pkg/request"
	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

type State struct {
	slotsUrl string // /slots
	maxSize  int64  // 1<<20 1MB
	client   *http.Client
}

func NewState(client *http.Client) State {
	return State{
		client:   client,
		slotsUrl: SlotsUrl(LlamaUrl()),
		maxSize:  MAXSIZE,
	}
}

func (s State) Slots(ctx context.Context, arguments json.RawMessage) ([]server.Content, error) {
	values, err := slotsEncode(arguments)
	if err != nil {
		return nil, err
	}

	content, err := request.Get(ctx, s.client, s.slotsUrl, values, s.maxSize, slotsDecode, nil)
	if err != nil {
		return nil, err
	}
	return content, nil
}
