// Package util provides validation utilities for input sanitization and validation.
package util

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/game/cards"
	"github.com/google/uuid"
)

var (
	// validCards has every card: rank (2-10, J, Q, K, A) + suit (S, H, D, C). All cards of a game are checked in every
	// action, and a map is much quicker than an expression
	validCards = func() map[string]bool {
		valid := make(map[string]bool)
		for _, rank := range []string{"2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K", "A"} {
			for _, suit := range cards.Suits {
				valid[rank+string(suit)] = true
			}
		}
		return valid
	}()
	// gameIDRegex validates game ID format (alphanumeric, underscores, hyphens)
	gameIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	// usernameRegex validates username format (alphanumeric, underscores, hyphens, 3-20 chars)
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,20}$`)
	// guestNameRegex is not exact about the case, so that nobody can look like a guest
	guestNameRegex = regexp.MustCompile(`(?i)^` + GuestNamePrefix + `\d+$`)
	// emailRegex is what browsers accept in <input type="email">, with a dot in the domain. The client has the same one.
	// It has no spaces or line breaks, so an address cannot add headers to a letter.
	emailRegex = regexp.MustCompile("^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$")
)

// GuestNamePrefix begins the names that the server gives to guests; a number follows.
const GuestNamePrefix = "guest-"

const (
	// MinUsernameLength is the minimum username length
	MinUsernameLength = 3
	// MaxUsernameLength is the maximum username length
	MaxUsernameLength = 20
	// MinPasswordLength is the minimum password length
	MinPasswordLength = 8
	// MaxPasswordLength prevents bcrypt DoS (bcrypt silently truncates at 72 bytes)
	MaxPasswordLength = 72
	// MaxEmailLength is the longest address that SMTP can deliver to
	MaxEmailLength = 254
	// MaxGameIDLength is the maximum game ID length
	MaxGameIDLength = 100
)

// CardFormatHelp is a short hint shown in card-related validation errors.
const CardFormatHelp = "Use rank + suit with no space, e.g. AS (ace of spades), 10H, KD. Ranks: 2–9, 10, J, Q, K, A. Suits: S, H, D, C."

// ValidateCard validates that a card string is in the correct format.
func ValidateCard(card string) error {
	if card == "" {
		return fmt.Errorf("card cannot be empty. %s", CardFormatHelp)
	}
	if !validCards[card] {
		return fmt.Errorf("%q is not a valid card. %s", card, CardFormatHelp)
	}
	return nil
}

// ValidateCards validates every card in a slice using ValidateCard.
func ValidateCards(hand []string) error {
	for i, c := range hand {
		if err := ValidateCard(c); err != nil {
			return fmt.Errorf("card #%d is invalid: %v", i+1, err)
		}
	}
	return nil
}

// ValidatePlayerID checks that the ID is a non-empty UUID (same format as users.id / players.id).
func ValidatePlayerID(playerID string) error {
	if playerID == "" {
		return fmt.Errorf("player id is missing")
	}
	if _, err := uuid.Parse(playerID); err != nil {
		return fmt.Errorf("player id must be a valid UUID")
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
func ValidateGameID(gameID string) error {
	if gameID == "" {
		return fmt.Errorf("game id is missing")
	}
	if len(gameID) > MaxGameIDLength {
		return fmt.Errorf("game id is too long (maximum %d characters)", MaxGameIDLength)
	}
	if !gameIDRegex.MatchString(gameID) {
		return fmt.Errorf("game id may only contain letters, numbers, underscores, and hyphens (no spaces or special characters)")
	}
	return nil
}

// ValidateUsername validates that a username meets the requirements.
func ValidateUsername(username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return apperr.New(apperr.UsernameRequired, "enter a username")
	}
	if len(username) < MinUsernameLength {
		return apperr.With(apperr.UsernameTooShort, apperr.Params{"min": MinUsernameLength},
			fmt.Sprintf("username must be at least %d characters long", MinUsernameLength))
	}
	if len(username) > MaxUsernameLength {
		return apperr.With(apperr.UsernameTooLong, apperr.Params{"max": MaxUsernameLength},
			fmt.Sprintf("username must be at most %d characters long", MaxUsernameLength))
	}
	if !usernameRegex.MatchString(username) {
		return apperr.New(apperr.UsernameInvalid, "username may only contain letters, numbers, underscores, and hyphens (3–20 characters)")
	}
	return nil
}

// IsGuestName reports whether only the server may give this name.
func IsGuestName(username string) bool { return guestNameRegex.MatchString(username) }

// NormalizeEmail returns the form in which emails are stored and compared: mail services ignore the case.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidateEmail validates a normalized email. Whether the address exists is not known.
func ValidateEmail(email string) error {
	if email == "" {
		return apperr.New(apperr.EmailRequired, "enter an email")
	}
	if len(email) > MaxEmailLength || !emailRegex.MatchString(email) {
		return apperr.New(apperr.EmailInvalid, "enter a valid email, such as name@example.com")
	}
	return nil
}

// ValidatePassword validates that a password meets the requirements.
func ValidatePassword(password string) error {
	if password == "" {
		return apperr.New(apperr.PasswordRequired, "enter a password")
	}
	if len(password) < MinPasswordLength {
		return apperr.With(apperr.PasswordTooShort, apperr.Params{"min": MinPasswordLength},
			fmt.Sprintf("password must be at least %d characters long", MinPasswordLength))
	}
	if len(password) > MaxPasswordLength {
		return apperr.With(apperr.PasswordTooLong, apperr.Params{"max": MaxPasswordLength},
			fmt.Sprintf("password must be at most %d characters long", MaxPasswordLength))
	}
	return nil
}
