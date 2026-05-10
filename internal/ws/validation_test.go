package ws

import "testing"

func TestValidateWebSocketMessage_nil(t *testing.T) {
	if err := ValidateWebSocketMessage(nil); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateMessageType_missing(t *testing.T) {
	if err := ValidateMessageType(WebSocketMessage{}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateSetReadyMessage(t *testing.T) {
	if err := ValidateSetReadyMessage(WebSocketMessage{"ready": true}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSetReadyMessage(WebSocketMessage{"ready": "true"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSetReadyMessage(WebSocketMessage{"ready": "maybe"}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidatePlayCardMessage(t *testing.T) {
	if err := ValidatePlayCardMessage(WebSocketMessage{
		"card": "AS",
	}); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePlayCardMessage(WebSocketMessage{
		"card":       "AS",
		"card_index": float64(3),
	}); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePlayCardMessage(WebSocketMessage{
		"card": "XX",
	}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateGetGameStateMessage(t *testing.T) {
	if err := ValidateGetGameStateMessage(WebSocketMessage{"game_id": "ab"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateGetGameStateMessage(WebSocketMessage{"game_id": "bad id"}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateWebSocketMessage_typeOnly(t *testing.T) {
	if err := ValidateWebSocketMessage(WebSocketMessage{"type": "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateWebSocketMessage(WebSocketMessage{"type": "end_turn", "x": 1}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateWebSocketMessage_unknownType(t *testing.T) {
	err := ValidateWebSocketMessage(WebSocketMessage{"type": "nope"})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestValidateWebSocketMessage_extraKey(t *testing.T) {
	err := ValidateWebSocketMessage(WebSocketMessage{
		"type":  "set_ready",
		"ready": true,
		"extra": "x",
	})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestRejectInvalidJSONValueKinds_null(t *testing.T) {
	err := rejectInvalidJSONValueKinds(WebSocketMessage{"type": nil})
	if err == nil {
		t.Fatal("want error")
	}
}
