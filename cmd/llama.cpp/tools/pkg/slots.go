package pkg

import (
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/william-dafriend/local-mcp/internal/pkg/server"
)

type slotsRequest struct {
	FailOnNoSlot bool `json:"fail_on_no_slot"`
}

func slotsEncode(arguments json.RawMessage) (url.Values, error) {
	var req slotsRequest
	if len(arguments) > 0 {
		if err := json.Unmarshal(arguments, &req); err != nil {
			return nil, fmt.Errorf("encode slots request: %w", err)
		}
	}

	query := url.Values{}
	if req.FailOnNoSlot {
		query.Set("fail_on_no_slot", "1")
	}

	return query, nil
}

type slotNextToken struct {
	NRemain  int `json:"n_remain"`
	NDecoded int `json:"n_decoded"`
}

type slotReply struct {
	ID           int           `json:"id"`
	IDTask       int           `json:"id_task"`
	NCtx         int           `json:"n_ctx"`
	IsProcessing bool          `json:"is_processing"`
	NextToken    slotNextToken `json:"next_token"`
}

func slotsDecode(data []byte) ([]server.Content, error) {
	if len(data) == 0 {
		return nil, nil
	}

	var reply []slotReply
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, fmt.Errorf("decode slots response: %w", err)
	}

	return slotContents(reply), nil
}

func slotContents(slots []slotReply) []server.Content {
	contents := make([]server.Content, len(slots))
	for i := range slots {
		contents[i] = server.Content{
			Type: "text",
			Text: slotText(slots[i]),
		}
	}

	return contents
}

func slotText(slot slotReply) string {
	state := "idle"
	if slot.IsProcessing {
		state = "processing"
	}

	return fmt.Sprintf("slot %d: %s (task %d, ctx %d, decoded %d, remaining %d)",
		slot.ID, state, slot.IDTask, slot.NCtx, slot.NextToken.NDecoded, slot.NextToken.NRemain)
}
