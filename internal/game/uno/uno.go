// Package uno has the rules of Uno for two players. It knows nothing about the database and network.
//
// The players get rid of their cards in turn: a card must have the color or the value of the last one, and the black
// cards go on anything. Whoever has no cards left wins; there is one deal and no points. With two players a reverse is
// the same as a skip: the player moves again.
//
// A card is a string: the color (R, Y, G, B), the value (0-9, S for skip, R for reverse, D for draw two) and a letter
// that tells apart equal cards, for example "R7a" and "R7b". The black cards have no color: "Wa" is a wild card and
// "Fa" a wild draw four.
package uno

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/game/cards"
)

const (
	// Colors are red, yellow, green and blue.
	Colors = "RYGB"

	startingCards = 7
	wildCopies    = "abcd"
)

// Values of the cards that do something. The other ones are the numbers.
const (
	Skip     = "S"
	Reverse  = "R"
	DrawTwo  = "D"
	Wild     = "W"
	WildFour = "F"
)

// NewDeck returns all the 108 cards in order: a zero and two of each other card in every color, and four of each
// black card.
func NewDeck() []string {
	deck := make([]string, 0, 108)
	for _, color := range Colors {
		for _, value := range "0123456789SRD" {
			deck = append(deck, string(color)+string(value)+"a")
			if value != '0' {
				deck = append(deck, string(color)+string(value)+"b")
			}
		}
	}
	for _, value := range []string{Wild, WildFour} {
		for _, letter := range wildCopies {
			deck = append(deck, value+string(letter))
		}
	}
	return deck
}

// allCards has the place of every card in the full deck.
var allCards = func() map[string]int {
	known := make(map[string]int)
	for i, card := range NewDeck() {
		known[card] = i
	}
	return known
}()

// IsCard reports whether there is such a card.
func IsCard(card string) bool {
	_, known := allCards[card]
	return known
}

// IsFullDeck reports whether these are all the cards, each of them once, in any order.
func IsFullDeck(cards []string) bool {
	if len(cards) != len(allCards) {
		return false
	}
	seen := make([]bool, len(allCards))
	for _, card := range cards {
		i, known := allCards[card]
		if !known || seen[i] {
			return false
		}
		seen[i] = true
	}
	return true
}

// IsColor reports whether it is one of Colors.
func IsColor(color string) bool { return len(color) == 1 && strings.Contains(Colors, color) }

// Color returns the color of a card, or "" for a black one.
func Color(card string) string {
	if len(card) != 3 {
		return ""
	}
	return card[:1]
}

// Value returns the number of a card or what it does.
func Value(card string) string {
	if len(card) < 2 {
		return ""
	}
	return card[len(card)-2 : len(card)-1]
}

// IsNumber reports whether the card does nothing special.
func IsNumber(card string) bool {
	value := Value(card)
	return value >= "0" && value <= "9"
}

// Fits reports whether the card goes on the top one, with the color in play. For a wild draw four see MayPlayFour too.
func Fits(card, top, color string) bool {
	return Color(card) == "" || Color(card) == color || Value(card) == Value(top)
}

// MayPlayFour reports whether a wild draw four is allowed: only without a card of the color in play.
func MayPlayFour(hand []string, color string) bool {
	return !slices.ContainsFunc(hand, func(card string) bool { return Color(card) == color })
}

// Player is a participant with their cards.
type Player struct {
	ID   string   `json:"id"`
	Hand []string `json:"hand,omitempty"`
}

// State is everything the rules depend on. Its methods are the moves: they need neither a database nor a connection.
// A rejected move returns an *apperr.Error and changes nothing.
//
// It is stored as JSON. Fields may be added, but the present names must stay: games in progress have them.
type State struct {
	Players  []Player `json:"players"`
	PlayerID string   `json:"player_id"`      // who is to move
	Deck     []string `json:"deck,omitempty"` // dealt from the beginning
	Played   []string `json:"played"`         // the last one is on the top
	Color    string   `json:"color"`          // in play: of the top card, or the one chosen for a black card
	// Drawn is the card that the player has just drawn and may play now
	Drawn string `json:"drawn,omitempty"`
	// Stuck is how many turns in a row have passed without a card to draw. After two of them the game is a draw
	Stuck int `json:"stuck,omitempty"`
}

// New deals the cards. The first one on the table is always a number. Who goes first is random.
func New(playerIDs []string) (*State, error) {
	if len(playerIDs) != 2 {
		return nil, fmt.Errorf("uno: %d players, want 2", len(playerIDs))
	}
	deck := NewDeck()
	cards.Shuffle(deck)
	s := &State{PlayerID: playerIDs[rand.IntN(2)]}
	for _, id := range playerIDs {
		s.Players = append(s.Players, Player{ID: id, Hand: slices.Clone(deck[:startingCards])})
		deck = deck[startingCards:]
	}
	first := slices.IndexFunc(deck, IsNumber) // there are 76 numbers, so one is left
	s.Played, s.Color = []string{deck[first]}, Color(deck[first])
	s.Deck = slices.Delete(deck, first, first+1)
	return s, nil
}

// Top returns the card on which the next one goes.
func (s *State) Top() string { return s.Played[len(s.Played)-1] }

// CurrentPlayerID returns whose move it is, or "" if the game is over.
func (s *State) CurrentPlayerID() string {
	if _, over := s.Result(); over {
		return ""
	}
	return s.PlayerID
}

func (s *State) opponent(playerID string) *Player {
	if s.Players[0].ID == playerID {
		return &s.Players[1]
	}
	return &s.Players[0]
}

func (s *State) player(id string) *Player {
	return &s.Players[slices.IndexFunc(s.Players, func(p Player) bool { return p.ID == id })]
}

func (s *State) checkTurn(playerID string) error {
	if _, over := s.Result(); over {
		return apperr.New(apperr.WrongPhase, "The game is over")
	}
	if s.PlayerID != playerID {
		return apperr.New(apperr.NotYourTurn, "It is not your turn")
	}
	return nil
}

// Play puts a card on the table. The color is needed only for a black card.
func (s *State) Play(playerID, card, color string) error {
	if err := s.checkTurn(playerID); err != nil {
		return err
	}
	p := s.player(playerID)
	if !slices.Contains(p.Hand, card) {
		return apperr.With(apperr.CardNotInHand, apperr.Params{"card": card}, fmt.Sprintf("You do not have the card %s", card))
	}
	if s.Drawn != "" && card != s.Drawn {
		return apperr.New(apperr.OnlyDrawnCard, "After drawing you can play only the drawn card")
	}
	if !Fits(card, s.Top(), s.Color) {
		return apperr.New(apperr.CardNotPlayable, "The card must have the color or the value of the last one")
	}
	if Value(card) == WildFour && !MayPlayFour(p.Hand, s.Color) {
		return apperr.New(apperr.WildFourNotAllowed, "A wild draw four is allowed only without cards of the color in play")
	}
	if Color(card) != "" {
		color = Color(card)
	} else if !IsColor(color) {
		return apperr.New(apperr.ColorRequired, "Choose a color for a black card")
	}

	p.Hand = slices.DeleteFunc(slices.Clone(p.Hand), func(c string) bool { return c == card })
	s.Played = append(slices.Clone(s.Played), card)
	s.Color, s.Drawn, s.Stuck = color, "", 0
	if len(p.Hand) == 0 {
		return nil // the game is over, so nobody draws
	}
	switch Value(card) {
	case Skip, Reverse:
	case DrawTwo:
		s.give(s.opponent(playerID), 2)
	case WildFour:
		s.give(s.opponent(playerID), 4)
	default:
		s.endTurn()
	}
	return nil
}

// Draw takes a card from the deck. If it can be played, the player decides about it, otherwise the turn is over. It
// is allowed also with a suitable card in the hand.
func (s *State) Draw(playerID string) error {
	if err := s.checkTurn(playerID); err != nil {
		return err
	}
	if s.Drawn != "" {
		return apperr.New(apperr.AlreadyDrawn, "You have already drawn a card")
	}
	p := s.player(playerID)
	if s.give(p, 1) == 0 {
		s.Stuck++
		s.endTurn()
		return nil
	}
	s.Stuck = 0
	card := p.Hand[len(p.Hand)-1]
	if Fits(card, s.Top(), s.Color) && (Value(card) != WildFour || MayPlayFour(p.Hand, s.Color)) {
		s.Drawn = card
		return nil
	}
	s.endTurn()
	return nil
}

// Pass keeps the drawn card and ends the turn.
func (s *State) Pass(playerID string) error {
	if err := s.checkTurn(playerID); err != nil {
		return err
	}
	if s.Drawn == "" {
		return apperr.New(apperr.DrawFirst, "Draw a card first")
	}
	s.endTurn()
	return nil
}

func (s *State) endTurn() {
	s.PlayerID, s.Drawn = s.opponent(s.PlayerID).ID, ""
}

// give deals up to n cards and returns how many there were. When the deck is over, the played cards are shuffled into
// a new one, except the top card.
func (s *State) give(p *Player, n int) int {
	for i := range n {
		if len(s.Deck) == 0 {
			last := len(s.Played) - 1
			if last == 0 {
				return i
			}
			s.Deck, s.Played = slices.Clone(s.Played[:last]), slices.Clone(s.Played[last:])
			cards.Shuffle(s.Deck)
		}
		p.Hand, s.Deck = append(slices.Clone(p.Hand), s.Deck[0]), s.Deck[1:]
	}
	return n
}

// Result reports whether somebody has no cards left, or nobody can go on: then it is a draw, and loserID is empty.
func (s *State) Result() (loserID string, over bool) {
	for _, p := range s.Players {
		if len(p.Hand) == 0 {
			return s.opponent(p.ID).ID, true
		}
	}
	return "", s.Stuck >= len(s.Players)
}
