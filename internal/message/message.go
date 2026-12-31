// Package message defines the format of messages that clients send over WebSocket.
package message

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Mupk0/cardGames/internal/game/uno"
	"github.com/Mupk0/cardGames/internal/util"
)

// Command is a checked message of a client: one of the types made from the schema, for example PlayCard.
type Command interface {
	// Type returns the name of the command.
	Type() string
}

// Move is a command that is a move in one kind of game.
type Move interface {
	Command
	// Game returns the kind of this game.
	Game() string
}

// Message is a client message as it has come, with any fields. Decode makes a Command from it.
type Message map[string]any

// Decode checks a message and returns its command.
func Decode(msg Message) (Command, error) {
	if err := Validate(msg); err != nil {
		return nil, err
	}
	return findClientMessage(msg.Type()).decode(msg), nil
}

// Type returns the command name.
func (m Message) Type() string { return m.String("type") }

// String returns a text field or "" if it is absent.
func (m Message) String(key string) string {
	s, _ := m[key].(string)
	return s
}

// Bool returns a boolean field, which may also be sent as the string "true" or "false".
func (m Message) Bool(key string) bool {
	if b, ok := m[key].(bool); ok {
		return b
	}
	return m.String(key) == "true"
}

// Int returns a whole number, which may also be sent as a string of digits, or 0 if it is absent.
func (m Message) Int(key string) int {
	if n, ok := m[key].(float64); ok {
		return int(n)
	}
	n, _ := strconv.Atoi(m.String(key))
	return n
}

// MaxCardIndex is the maximum accepted hand index in play_card (sanity bound).
const MaxCardIndex = 64

// clientMessage is a message that clients may send, see clientMessages.
type clientMessage struct {
	name   string
	fields []clientField         // besides the type
	decode func(Message) Command // the message must be valid
}

type clientField struct {
	name     string
	optional bool
}

func findClientMessage(msgType string) *clientMessage {
	i := slices.IndexFunc(clientMessages, func(m clientMessage) bool { return m.name == msgType })
	if i < 0 {
		return nil
	}
	return &clientMessages[i]
}

func validateAllowedKeys(msg Message, known *clientMessage) error {
	for k := range msg {
		if k != "type" && !slices.ContainsFunc(known.fields, func(f clientField) bool { return f.name == k }) {
			return fmt.Errorf("unknown field %q — remove it or use a different message type (type was %q)", k, known.name)
		}
	}
	return nil
}

// rejectInvalidJSONValueKinds rejects null, objects, and arrays for any field.
func rejectInvalidJSONValueKinds(msg Message) error {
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

// validateKind validates the optional field "kind". Which games there are, the lobby knows.
func validateKind(msg Message) error {
	if _, exists := msg["kind"]; exists && msg.String("kind") == "" {
		return fmt.Errorf("\"kind\" must be the name of a game, e.g. \"durak\"; without it the game is Durak")
	}
	return nil
}

// validateOnlyKind validates a message that has no other fields than "kind".
func validateOnlyKind(msg Message) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	return validateKind(msg)
}

// validateSetReady validates a "set_ready" message.
func validateSetReady(msg Message) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	if err := validateKind(msg); err != nil {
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

// validateCardField validates the required "card" field.
func validateCardField(msg Message) error {
	card, ok := msg["card"].(string)
	if !ok {
		return fmt.Errorf("\"card\" must be text (a string), e.g. \"AS\" or \"10H\"")
	}
	if card == "" {
		return fmt.Errorf("set \"card\" to the card you play, e.g. \"AS\" or \"10H\"")
	}
	return util.ValidateCard(card)
}

// validatePlayCard validates a "play_card" message.
func validatePlayCard(msg Message) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}

	if err := validateCardField(msg); err != nil {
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

// validateSelectDefence validates a "select_defence" message.
func validateSelectDefence(msg Message) error {
	if _, ok := msg["attack_card"]; !ok {
		return fmt.Errorf("set \"attack_card\" to the card you beat")
	}
	return validatePlayCard(msg)
}

// validateUnselectCard validates an "unselect_card" message.
func validateUnselectCard(msg Message) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	return validateCardField(msg)
}

// validateUnoPlay validates a "uno_play" message. Whether the card needs a color, the rules know.
func validateUnoPlay(msg Message) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	if !uno.IsCard(msg.String("card")) {
		return fmt.Errorf("set \"card\" to a card of Uno, e.g. \"R7a\" or \"Wb\"")
	}
	if _, exists := msg["color"]; exists && !uno.IsColor(msg.String("color")) {
		return fmt.Errorf("\"color\" must be one of the letters %s", uno.Colors)
	}
	return nil
}

// maxAmount is more chips than any game has.
const maxAmount = 1_000_000

// validatePokerRaise validates a "poker_raise" message. How much may be bet, the rules know.
func validatePokerRaise(msg Message) error {
	if n, ok := msg["amount"].(float64); !ok || math.Trunc(n) != n || n < 1 || n > maxAmount {
		return fmt.Errorf("\"amount\" must be a whole number of chips, e.g. 100")
	}
	return nil
}

// validateGetGameState validates a "get_game_state" message.
func validateGetGameState(msg Message) error {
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

// validateType validates that a message has a valid type field.
func validateType(msg Message) error {
	msgType, ok := msg["type"].(string)
	if !ok || msgType == "" {
		return fmt.Errorf("send a JSON object with a \"type\" field (string), e.g. {\"type\":\"play_card\", ...}")
	}

	if findClientMessage(msgType) == nil {
		names := make([]string, 0, len(clientMessages))
		for _, m := range clientMessages {
			names = append(names, m.name)
		}
		return fmt.Errorf("unknown command %q. Allowed: %s", msgType, strings.Join(names, ", "))
	}

	return nil
}

// maxInviteCodeLength is more than any code has.
const maxInviteCodeLength = 64

func validateAcceptInvite(msg Message) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	if code := msg.String("code"); code == "" || len(code) > maxInviteCodeLength {
		return fmt.Errorf("\"code\" must be the text from an invite link, up to %d characters", maxInviteCodeLength)
	}
	return nil
}

func validateTypeOnlyMessage(msg Message, msgType string) error {
	if err := rejectInvalidJSONValueKinds(msg); err != nil {
		return err
	}
	if len(msg) != 1 {
		return fmt.Errorf("for %q, send only {\"type\":\"%s\"} with no other fields", msgType, msgType)
	}
	return nil
}

// Validate validates a complete WebSocket message.
func Validate(msg Message) error {
	if msg == nil {
		return fmt.Errorf("send a JSON object { ... }, not an array or plain value")
	}

	if err := validateType(msg); err != nil {
		return err
	}

	known := findClientMessage(msg.Type())
	if err := validateAllowedKeys(msg, known); err != nil {
		return err
	}
	if len(known.fields) == 0 {
		return validateTypeOnlyMessage(msg, known.name)
	}

	switch known.name {
	case TypeSetReady:
		return validateSetReady(msg)
	case TypeCreateInvite, TypeAcceptBot:
		return validateOnlyKind(msg)
	case TypePlayCard:
		return validatePlayCard(msg)
	case TypeSelectDefence:
		return validateSelectDefence(msg)
	case TypeUnselectCard:
		return validateUnselectCard(msg)
	case TypeUnoPlay:
		return validateUnoPlay(msg)
	case TypePokerRaise:
		return validatePokerRaise(msg)
	case TypeGetGameState:
		return validateGetGameState(msg)
	case TypeWatchGame:
		if msg.String("game_id") == "" {
			return fmt.Errorf("\"game_id\" must be the id of a game from list_games")
		}
		return validateGetGameState(msg)
	case TypeAcceptInvite:
		return validateAcceptInvite(msg)
	default:
		return fmt.Errorf("no validation for the command %q", known.name)
	}
}
