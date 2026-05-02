// Package util provides validation utilities for input sanitization and validation.
package util

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

var (
	// cardRegex validates card format: value (2-9, A, J, Q, K, 10) + suit (S, H, D, C)
	cardRegex = regexp.MustCompile(`^([2-9]|10|[AJQK])[SHDC]$`)
	// gameIDRegex validates game ID format (alphanumeric, underscores, hyphens)
	gameIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	// usernameRegex validates username format (alphanumeric, underscores, 3-20 chars)
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_]{3,20}$`)
)

const (
	// MinUsernameLength is the minimum username length
	MinUsernameLength = 3
	// MaxUsernameLength is the maximum username length
	MaxUsernameLength = 20
	// MinPasswordLength is the minimum password length
	MinPasswordLength = 6
	// MaxGameIDLength is the maximum game ID length
	MaxGameIDLength = 100
)

// ValidateCard validates that a card string is in the correct format.
// Format: value (2-9, 10, A, J, Q, K) + suit (S, H, D, C)
// Examples: "AS", "10H", "KD", "2C"
func ValidateCard(card string) error {
	if card == "" {
		return fmt.Errorf("card cannot be empty")
	}
	if !cardRegex.MatchString(card) {
		return fmt.Errorf("invalid card format: %s (expected format: value + suit, e.g., AS, 10H, KD)", card)
	}
	return nil
}

// ValidateCards validates every card in a slice using ValidateCard.
func ValidateCards(cards []string) error {
	for i, c := range cards {
		if err := ValidateCard(c); err != nil {
			return fmt.Errorf("cards[%d]: %w", i, err)
		}
	}
	return nil
}

// ValidatePlayerID checks that the ID is a non-empty UUID (same format as users.id / players.id).
func ValidatePlayerID(playerID string) error {
	if playerID == "" {
		return fmt.Errorf("player ID cannot be empty")
	}
	if _, err := uuid.Parse(playerID); err != nil {
		return fmt.Errorf("invalid player ID: %w", err)
	}
	return nil
}

// ValidateOptionalPlayerID validates playerID with ValidatePlayerID when non-empty.
func ValidateOptionalPlayerID(playerID string) error {
	if playerID == "" {
		return nil
	}
	return ValidatePlayerID(playerID)
}

// ValidateGameID validates that a game ID is in the correct format.
// Game IDs should be alphanumeric with underscores or hyphens, max 100 characters.
func ValidateGameID(gameID string) error {
	if gameID == "" {
		return fmt.Errorf("game ID cannot be empty")
	}
	if len(gameID) > MaxGameIDLength {
		return fmt.Errorf("game ID too long: max %d characters", MaxGameIDLength)
	}
	if !gameIDRegex.MatchString(gameID) {
		return fmt.Errorf("invalid game ID format: %s (only alphanumeric, underscores, and hyphens allowed)", gameID)
	}
	return nil
}

// ValidateUsername validates that a username meets the requirements.
// Username must be 3-20 characters, alphanumeric with underscores only.
func ValidateUsername(username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return fmt.Errorf("username is required")
	}
	if len(username) < MinUsernameLength {
		return fmt.Errorf("username must be at least %d characters", MinUsernameLength)
	}
	if len(username) > MaxUsernameLength {
		return fmt.Errorf("username must be at most %d characters", MaxUsernameLength)
	}
	if !usernameRegex.MatchString(username) {
		return fmt.Errorf("username can only contain letters, numbers, and underscores")
	}
	return nil
}

// ValidatePassword validates that a password meets the requirements.
func ValidatePassword(password string) error {
	if password == "" {
		return fmt.Errorf("password is required")
	}
	if len(password) < MinPasswordLength {
		return fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	}
	return nil
}
