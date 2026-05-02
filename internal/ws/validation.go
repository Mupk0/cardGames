// Package ws provides validation for WebSocket messages.
package ws

import (
	"fmt"
	"math"
	"strconv"

	"github.com/example/cardgame-backend/internal/util"
)

// MaxCardIndex is the maximum accepted hand index in play_card (sanity bound).
const MaxCardIndex = 64

// allowedKeys lists permitted top-level JSON keys per message type.
var allowedKeys = map[string][]string{
	"set_ready":       {"type", "ready"},
	"play_card":       {"type", "card", "card_index", "defending_card", "attack_card"},
	"get_game_state":  {"type", "game_id"},
	"end_turn":        {"type"},
	"give_up":         {"type"},
	"pickup":          {"type"},
	"leave_lobby":     {"type"},
	"get_user_info":   {"type"},
	"get_active_game": {"type"},
}

func validateAllowedKeys(msg WebSocketMessage, msgType string) error {
	allowed, ok := allowedKeys[msgType]
	if !ok {
		return fmt.Errorf("unsupported message type %q for field checking", msgType)
	}
	set := make(map[string]struct{}, len(allowed))
	for _, k := range allowed {
		set[k] = struct{}{}
	}
	for k := range msg {
		if _, ok := set[k]; !ok {
			return fmt.Errorf("unknown field %q — remove it or use a different message type (type was %q)", k, msgType)
		}
	}
	return nil
}

// rejectInvalidJSONValueKinds rejects null, objects, and arrays for any field.
func rejectInvalidJSONValueKinds(msg WebSocketMessage) error {
	for k, v := range msg {
		if v == nil {
			return fmt.Errorf("field %q cannot be null — omit it or use a string, number, or boolean", k)
		}
		switch v.(type) {
		case map[string]interface{}:
			return fmt.Errorf("field %q cannot be an object — use a simple value (string, number, or boolean)", k)
		case []interface{}:
			return fmt.Errorf("field %q cannot be an array — use a simple value", k)
		}
	}
	return nil
}

// ValidateSetReadyMessage validates a "set_ready" message.
func ValidateSetReadyMessage(msg WebSocketMessage) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	raw, ok := msg["ready"]
	if !ok {
		return fmt.Errorf("add a \"ready\" field (true or false)")
	}
	switch v := raw.(type) {
	case bool:
		return nil
	case string:
		if v == "true" || v == "false" {
			return nil
		}
		return fmt.Errorf("if \"ready\" is a string, it must be exactly \"true\" or \"false\"")
	default:
		return fmt.Errorf("\"ready\" must be true/false (boolean) or the strings \"true\" or \"false\"")
	}
}

// parseCardIndex parses card_index from JSON (number or decimal string).
func parseCardIndex(raw interface{}) error {
	switch v := raw.(type) {
	case float64:
		if math.Trunc(v) != v || math.IsInf(v, 0) || math.IsNaN(v) {
			return fmt.Errorf("card_index must be a whole number (integer), not a fraction")
		}
		if v < 0 || v > MaxCardIndex {
			return fmt.Errorf("card_index must be between 0 and %d", MaxCardIndex)
		}
		return nil
	case string:
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("card_index must be a whole number (e.g. 0, 1, 2)")
		}
		if n < 0 || n > MaxCardIndex {
			return fmt.Errorf("card_index must be between 0 and %d", MaxCardIndex)
		}
		return nil
	default:
		return fmt.Errorf("card_index must be a number or a string of digits")
	}
}

// ValidatePlayCardMessage validates a "play_card" message.
func ValidatePlayCardMessage(msg WebSocketMessage) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}

	card, ok := msg["card"].(string)
	if !ok {
		return fmt.Errorf("\"card\" must be text (a string), e.g. \"AS\" or \"10H\"")
	}
	if card == "" {
		return fmt.Errorf("set \"card\" to the card you play, e.g. \"AS\" or \"10H\"")
	}
	if err := util.ValidateCard(card); err != nil {
		return err
	}

	if cardIndexRaw, exists := msg["card_index"]; exists {
		if err := parseCardIndex(cardIndexRaw); err != nil {
			return fmt.Errorf("invalid card_index: %v", err)
		}
	}

	if defendingCardRaw, exists := msg["defending_card"]; exists {
		defendingCard, ok := defendingCardRaw.(string)
		if !ok {
			return fmt.Errorf("\"defending_card\" must be text (a string)")
		}
		if defendingCard == "" {
			return fmt.Errorf("if you send defending_card, it must be a real card (non-empty), e.g. \"KD\"")
		}
		if err := util.ValidateCard(defendingCard); err != nil {
			return fmt.Errorf("defending_card: %v", err)
		}
	}

	if attackCardRaw, exists := msg["attack_card"]; exists {
		attackCard, ok := attackCardRaw.(string)
		if !ok {
			return fmt.Errorf("\"attack_card\" must be text (a string)")
		}
		if attackCard == "" {
			return fmt.Errorf("if you send attack_card, it must name the attack card to beat (non-empty)")
		}
		if err := util.ValidateCard(attackCard); err != nil {
			return fmt.Errorf("attack_card: %v", err)
		}
	}

	return nil
}

// ValidateGetGameStateMessage validates a "get_game_state" message.
func ValidateGetGameStateMessage(msg WebSocketMessage) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	if gameIDRaw, exists := msg["game_id"]; exists {
		gameID, ok := gameIDRaw.(string)
		if !ok {
			return fmt.Errorf("\"game_id\" must be text (a string), not a number — put quotes around it in JSON")
		}
		if gameID != "" {
			if err := util.ValidateGameID(gameID); err != nil {
				return fmt.Errorf("game_id: %v", err)
			}
		}
	}
	return nil
}

// ValidateMessageType validates that a message has a valid type field.
func ValidateMessageType(msg WebSocketMessage) error {
	msgType, ok := msg["type"].(string)
	if !ok || msgType == "" {
		return fmt.Errorf("send a JSON object with a \"type\" field (string), e.g. {\"type\":\"play_card\", ...}")
	}

	validTypes := map[string]bool{
		"set_ready":         true,
		"play_card":         true,
		"end_turn":          true,
		"get_game_state":    true,
		"give_up":           true,
		"pickup":            true,
		"leave_lobby":       true,
		"get_user_info":     true,
		"get_active_game":   true,
	}

	if !validTypes[msgType] {
		return fmt.Errorf("unknown command %q. Allowed: set_ready, play_card, end_turn, get_game_state, give_up, pickup, leave_lobby, get_user_info, get_active_game", msgType)
	}

	return nil
}

func validateTypeOnlyMessage(msg WebSocketMessage, msgType string) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	if len(msg) != 1 {
		return fmt.Errorf("for %q, send only {\"type\":\"%s\"} with no other fields", msgType, msgType)
	}
	return nil
}

// ValidateWebSocketMessage validates a complete WebSocket message.
func ValidateWebSocketMessage(msg WebSocketMessage) error {
	if msg == nil {
		return fmt.Errorf("send a JSON object { ... }, not an array or plain value")
	}

	if err := ValidateMessageType(msg); err != nil {
		return err
	}

	msgType := msg["type"].(string)

	if err := validateAllowedKeys(msg, msgType); err != nil {
		return err
	}

	switch msgType {
	case "set_ready":
		return ValidateSetReadyMessage(msg)
	case "play_card":
		return ValidatePlayCardMessage(msg)
	case "get_game_state":
		return ValidateGetGameStateMessage(msg)
	case "end_turn", "give_up", "pickup", "leave_lobby", "get_user_info", "get_active_game":
		return validateTypeOnlyMessage(msg, msgType)
	default:
		return fmt.Errorf("unknown command %q", msgType)
	}
}
