// Package ws provides validation for WebSocket messages.
package ws

import (
	"fmt"
	"strconv"

	"github.com/example/cardgame-backend/internal/util"
)

// ValidatePlayerID validates that a player ID is in the correct format.
// Player IDs should be non-empty strings (typically UUIDs).
func ValidatePlayerID(playerID string) error {
	if playerID == "" {
		return fmt.Errorf("player ID cannot be empty")
	}
	if len(playerID) > 100 {
		return fmt.Errorf("player ID too long: max 100 characters")
	}
	// Player IDs are typically UUIDs, but we'll allow alphanumeric with common separators
	// This is more permissive than strict UUID validation
	return nil
}

// ValidateSetReadyMessage validates a "set_ready" message.
func ValidateSetReadyMessage(msg WebSocketMessage) error {
	ready, ok := msg["ready"].(bool)
	if !ok {
		// Try to parse as string "true"/"false"
		if readyStr, ok := msg["ready"].(string); ok {
			if readyStr == "true" {
				return nil
			} else if readyStr == "false" {
				return nil
			}
		}
		return fmt.Errorf("invalid 'ready' field: must be a boolean (true or false)")
	}
	_ = ready // ready is valid
	return nil
}

// ValidatePlayCardMessage validates a "play_card" message.
func ValidatePlayCardMessage(msg WebSocketMessage) error {
	// Card is required
	card, ok := msg["card"].(string)
	if !ok || card == "" {
		return fmt.Errorf("invalid 'card' field: must be a non-empty string (e.g., 'AS', '10H', 'KD')")
	}

	// Validate card format
	if err := util.ValidateCard(card); err != nil {
		return fmt.Errorf("invalid card: %w", err)
	}

	// card_index is optional but if present must be a valid integer
	if cardIndexRaw, exists := msg["card_index"]; exists {
		cardIndex, ok := cardIndexRaw.(float64) // JSON numbers are float64
		if !ok {
			// Try string conversion
			if cardIndexStr, ok := cardIndexRaw.(string); ok {
				parsed, err := strconv.Atoi(cardIndexStr)
				if err != nil {
					return fmt.Errorf("invalid 'card_index' field: must be an integer")
				}
				cardIndex = float64(parsed)
			} else {
				return fmt.Errorf("invalid 'card_index' field: must be an integer")
			}
		}
		if cardIndex < 0 {
			return fmt.Errorf("invalid 'card_index' field: must be non-negative")
		}
	}

	// defending_card is optional but if present must be a valid card
	if defendingCardRaw, exists := msg["defending_card"]; exists {
		defendingCard, ok := defendingCardRaw.(string)
		if !ok || defendingCard == "" {
			return fmt.Errorf("invalid 'defending_card' field: must be a non-empty string (e.g., 'AS', '10H', 'KD')")
		}
		if err := util.ValidateCard(defendingCard); err != nil {
			return fmt.Errorf("invalid defending_card: %w", err)
		}
	}

	return nil
}

// ValidateGetGameStateMessage validates a "get_game_state" message.
func ValidateGetGameStateMessage(msg WebSocketMessage) error {
	// game_id is optional, but if present must be valid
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

	// Validate that type is one of the known message types
	validTypes := map[string]bool{
		"set_ready":      true,
		"play_card":      true,
		"end_turn":       true,
		"get_game_state": true,
		"give_up":        true,
		"pickup":         true,
		"leave_lobby":    true,
		"get_user_info":  true,
		"get_active_game": true,
	}

	if !validTypes[msgType] {
		return fmt.Errorf("unknown message type: %s (valid types: set_ready, play_card, end_turn, get_game_state, give_up, pickup, leave_lobby, get_user_info, get_active_game)", msgType)
	}

	return nil
}

// ValidateWebSocketMessage validates a complete WebSocket message.
// This should be called before processing any message.
func ValidateWebSocketMessage(msg WebSocketMessage) error {
	// Validate message type
	if err := ValidateMessageType(msg); err != nil {
		return err
	}

	msgType := msg["type"].(string)

	// Validate message-specific fields
	switch msgType {
	case "set_ready":
		return ValidateSetReadyMessage(msg)
	case "play_card":
		return ValidatePlayCardMessage(msg)
	case "get_game_state":
		return ValidateGetGameStateMessage(msg)
	case "end_turn", "give_up", "pickup", "leave_lobby", "get_user_info", "get_active_game":
		// These messages don't require additional fields
		return nil
	default:
		// This shouldn't happen if ValidateMessageType worked, but just in case
		return fmt.Errorf("unknown message type: %s", msgType)
	}
}

