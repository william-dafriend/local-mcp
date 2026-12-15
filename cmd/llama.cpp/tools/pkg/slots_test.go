package pkg

import (
	"encoding/json"
	"testing"
)

func TestSlotsParseSlots(t *testing.T) {
	data := []byte(`[
		{
			"id": 0,
			"id_task": 135,
			"n_ctx": 65536,
			"speculative": false,
			"is_processing": true,
			"params": {"n_predict": -1, "seed": 4294967295, "samplers": ["top_k"]},
			"next_token": {"has_next_token": true, "has_new_line": false, "n_remain": -1, "n_decoded": 0}
		},
		{
			"id": 1,
			"id_task": 0,
			"n_ctx": 65536,
			"is_processing": false,
			"next_token": {"has_next_token": false, "has_new_line": true, "n_remain": -1, "n_decoded": 136}
		}
	]`)

	content, err := slotsDecode(data)
	if err != nil {
		t.Fatalf("parse should succeed, got %v", err)
	}
	if len(content) != 2 {
		t.Fatalf("two slots should yield two content items, got %d", len(content))
	}
	if content[0].Type != "text" {
		t.Fatalf("unexpected content type: %q", content[0].Type)
	}
	if content[0].Text != "slot 0: processing (task 135, ctx 65536, decoded 0, remaining -1)" {
		t.Fatalf("unexpected first slot text: %q", content[0].Text)
	}
	if content[1].Text != "slot 1: idle (task 0, ctx 65536, decoded 136, remaining -1)" {
		t.Fatalf("unexpected second slot text: %q", content[1].Text)
	}
}

func TestSlotsParseKeepsSlotOrder(t *testing.T) {
	data := []byte(`[{"id": 2, "is_processing": true}, {"id": 0, "is_processing": true}, {"id": 1, "is_processing": true}]`)

	content, err := slotsDecode(data)
	if err != nil {
		t.Fatalf("parse should succeed, got %v", err)
	}
	if len(content) != 3 {
		t.Fatalf("three slots should yield three content items, got %d", len(content))
	}
	if content[0].Text != "slot 2: processing (task 0, ctx 0, decoded 0, remaining 0)" ||
		content[2].Text != "slot 1: processing (task 0, ctx 0, decoded 0, remaining 0)" {
		t.Fatalf("slot order must be preserved, got %v", content)
	}
}

func TestSlotsParseEmptyArray(t *testing.T) {
	content, err := slotsDecode([]byte(`[]`))
	if err != nil {
		t.Fatalf("empty array should not error, got %v", err)
	}
	if len(content) != 0 {
		t.Fatalf("empty array should yield no content, got %v", content)
	}
}

func TestSlotsParseEmptyBody(t *testing.T) {
	content, err := slotsDecode(nil)
	if err != nil {
		t.Fatalf("empty body should not error, got %v", err)
	}
	if content != nil {
		t.Fatalf("empty body should yield no content, got %v", content)
	}
}

func TestSlotsParseInvalidJSON(t *testing.T) {
	if _, err := slotsDecode([]byte("not json")); err == nil {
		t.Fatal("malformed response should return an error")
	}
}

func TestSlotsEncode(t *testing.T) {
	values, err := slotsEncode(json.RawMessage(`{"fail_on_no_slot": true}`))
	if err != nil {
		t.Fatalf("encode should succeed, got %v", err)
	}
	if values.Get("fail_on_no_slot") != "1" {
		t.Fatalf("fail_on_no_slot = %q, want %q", values.Get("fail_on_no_slot"), "1")
	}
	if encoded := values.Encode(); encoded != "fail_on_no_slot=1" {
		t.Fatalf("encoded = %q, want %q", encoded, "fail_on_no_slot=1")
	}
}

func TestSlotsEncodeWithoutFlag(t *testing.T) {
	for _, arguments := range [][]byte{nil, []byte(`{}`), []byte(`{"fail_on_no_slot": false}`)} {
		values, err := slotsEncode(arguments)
		if err != nil {
			t.Fatalf("encode should succeed, got %v", err)
		}
		if len(values) != 0 {
			t.Fatalf("unset flag should yield empty values, got %v", values)
		}
		if encoded := values.Encode(); encoded != "" {
			t.Fatalf("unset flag should encode empty, got %q", encoded)
		}
	}
}

func TestSlotsEncodeInvalidArgs(t *testing.T) {
	if _, err := slotsEncode(json.RawMessage("not json")); err == nil {
		t.Fatal("malformed arguments should return an error")
	}
}
