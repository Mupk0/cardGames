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
		return fmt.Errorf("internal: no allowed-keys list for type %q", msgType)
	}
	set := make(map[string]struct{}, len(allowed))
	for _, k := range allowed {
		set[k] = struct{}{}
	}
	for k := range msg {
		if _, ok := set[k]; !ok {
			return fmt.Errorf("unknown field %q for message type %q", k, msgType)
		}
	}
	return nil
}

// rejectInvalidJSONValueKinds rejects null, objects, and arrays for any field.
func rejectInvalidJSONValueKinds(msg WebSocketMessage) error {
	for k, v := range msg {
		if v == nil {
			return fmt.Errorf("field %q must not be null", k)
		}
		switch v.(type) {
		case map[string]interface{}:
			return fmt.Errorf("field %q must not be a JSON object", k)
		case []interface{}:
			return fmt.Errorf("field %q must not be a JSON array", k)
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
		return fmt.Errorf("missing required field 'ready'")
	}
	switch v := raw.(type) {
	case bool:
		return nil
	case string:
		if v == "true" || v == "false" {
			return nil
		}
		return fmt.Errorf("invalid 'ready' field: string must be \"true\" or \"false\"")
	default:
		return fmt.Errorf("invalid 'ready' field: must be a boolean or string \"true\"/\"false\"")
	}
}

// parseCardIndex parses card_index from JSON (number or decimal string).
func parseCardIndex(raw interface{}) (int, error) {
	switch v := raw.(type) {
	case float64:
		if math.Trunc(v) != v || math.IsInf(v, 0) || math.IsNaN(v) {
			return 0, fmt.Errorf("must be an integer")
		}
		if v < 0 || v > MaxCardIndex {
			return 0, fmt.Errorf("must be between 0 and %d", MaxCardIndex)
		}
		return int(v), nil
	case string:
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, fmt.Errorf("must be an integer")
		}
		if n < 0 || n > MaxCardIndex {
			return 0, fmt.Errorf("must be between 0 and %d", MaxCardIndex)
		}
		return n, nil
	default:
		return 0, fmt.Errorf("must be a number or decimal string")
	}
}

// ValidatePlayCardMessage validates a "play_card" message.
func ValidatePlayCardMessage(msg WebSocketMessage) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}

	card, ok := msg["card"].(string)
	if !ok {
		return fmt.Errorf("invalid 'card' field: must be a string")
	}
	if card == "" {
		return fmt.Errorf("invalid 'card' field: must be non-empty (e.g., 'AS', '10H', 'KD')")
	}
	if err := util.ValidateCard(card); err != nil {
		return fmt.Errorf("invalid card: %w", err)
	}

	if cardIndexRaw, exists := msg["card_index"]; exists {
		if _, err := parseCardIndex(cardIndexRaw); err != nil {
			return fmt.Errorf("invalid 'card_index' field: %w", err)
		}
	}

	if defendingCardRaw, exists := msg["defending_card"]; exists {
		defendingCard, ok := defendingCardRaw.(string)
		if !ok {
			return fmt.Errorf("invalid 'defending_card' field: must be a string")
		}
		if defendingCard == "" {
			return fmt.Errorf("invalid 'defending_card' field: must be non-empty when provided")
		}
		if err := util.ValidateCard(defendingCard); err != nil {
			return fmt.Errorf("invalid defending_card: %w", err)
		}
	}

	if attackCardRaw, exists := msg["attack_card"]; exists {
		attackCard, ok := attackCardRaw.(string)
		if !ok {
			return fmt.Errorf("invalid 'attack_card' field: must be a string")
		}
		if attackCard == "" {
			return fmt.Errorf("invalid 'attack_card' field: must be non-empty when provided")
		}
		if err := util.ValidateCard(attackCard); err != nil {
			return fmt.Errorf("invalid attack_card: %w", err)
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
			return fmt.Errorf("invalid 'game_id' field: must be a string")
		}
		if gameID != "" {
			if err := util.ValidateGameID(gameID); err != nil {
				return fmt.Errorf("invalid game_id: %w", err)
			}
		}
	}
	return nil
}

// ValidateMessageType validates that a message has a valid type field.
func ValidateMessageType(msg WebSocketMessage) error {
	msgType, ok := msg["type"].(string)
	if !ok || msgType == "" {
		return fmt.Errorf("message must have a 'type' field as a non-empty string")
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
		return fmt.Errorf("unknown message type: %s (valid types: set_ready, play_card, end_turn, get_game_state, give_up, pickup, leave_lobby, get_user_info, get_active_game)", msgType)
	}

	return nil
}

func validateTypeOnlyMessage(msg WebSocketMessage, msgType string) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	if len(msg) != 1 {
		return fmt.Errorf("message type %q must only contain field \"type\"", msgType)
	}
	return nil
}

// ValidateWebSocketMessage validates a complete WebSocket message.
// This should be called before processing any message.
func ValidateWebSocketMessage(msg WebSocketMessage) error {
	if msg == nil {
		return fmt.Errorf("message must be a JSON object")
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
		return fmt.Errorf("unknown message type: %s", msgType)
	}
}
