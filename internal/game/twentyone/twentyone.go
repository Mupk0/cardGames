// Package twentyone has the rules of Twenty-one ("Ochko") for two players. It knows nothing about the database
// and network.
//
// A game is several deals. In each of them the player takes cards first and the dealer after that; whoever is closer
// to 21 wins the deal. There are no bets.
package twentyone

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/game/cards"
)

const (
	// DealsToWin is how many deals win the game.
	DealsToWin = 5
	// Limit is the best number of points. A hand with more loses at once, except two aces.
	Limit = 21

	startingCards = 2
)

var cardPoints = map[string]int{"6": 6, "7": 7, "8": 8, "9": 9, "10": 10, "J": 2, "Q": 3, "K": 4, "A": 11}

// Player is a participant with their cards in this deal.
type Player struct {
	ID   string   `json:"id"`
	Hand []string `json:"hand,omitempty"`
	Won  int      `json:"won"` // deals
}

// Deal is a finished deal. Only now may both players see all the cards.
type Deal struct {
	DealerID string              `json:"dealer_id"`
	WinnerID string              `json:"winner_id"`
	Hands    map[string][]string `json:"hands"` // by player
}

// State is everything the rules depend on. Its methods are the moves: they need neither a database nor a
// connection. A rejected move returns an *apperr.Error and changes nothing.
//
// It is stored as JSON. Fields may be added, but the present names must stay: games in progress have them.
type State struct {
	Players  []Player `json:"players"`
	DealerID string   `json:"dealer_id"`
	Number   int      `json:"deal"`           // of this deal, from 1
	Deck     []string `json:"deck,omitempty"` // dealt from the beginning
	// DealersTurn is true when the other player has stopped
	DealersTurn bool  `json:"dealers_turn,omitempty"`
	LastDeal    *Deal `json:"last_deal,omitempty"`
}

// New starts a game with its first deal. Who deals first is random.
func New(playerIDs []string) (*State, error) {
	if len(playerIDs) != 2 {
		return nil, fmt.Errorf("twentyone: %d players, want 2", len(playerIDs))
	}
	s := &State{Players: []Player{{ID: playerIDs[0]}, {ID: playerIDs[1]}}}
	s.deal(playerIDs[rand.IntN(2)])
	return s, nil
}

// deal starts the next deal with a full deck, so nobody gains from remembering the cards of the last one.
func (s *State) deal(dealerID string) {
	s.Number++
	s.DealerID, s.DealersTurn = dealerID, false
	s.Deck = cards.NewDeck("6", "7", "8", "9", "10", "J", "Q", "K", "A")
	for i := range s.Players {
		s.Players[i].Hand = slices.Clone(s.Deck[:startingCards])
		s.Deck = s.Deck[startingCards:]
	}
}

// IsNewDeal reports whether nobody has moved in this deal.
func (s *State) IsNewDeal() bool {
	return !s.DealersTurn && len(s.player(s.opponent(s.DealerID)).Hand) == startingCards
}

// Points returns the sum of the cards. Two aces are 22, but see IsTwoAces.
func Points(hand []string) int {
	sum := 0
	for _, card := range hand {
		sum += cardPoints[cards.Rank(card)]
	}
	return sum
}

// IsTwoAces reports whether the hand is the best one, which beats even 21.
func IsTwoAces(hand []string) bool {
	return len(hand) == 2 && cards.Rank(hand[0]) == "A" && cards.Rank(hand[1]) == "A"
}

// IsBust reports whether the hand has too many points.
func IsBust(hand []string) bool { return Points(hand) > Limit && !IsTwoAces(hand) }

// IsComplete reports whether another card could only do harm.
func IsComplete(hand []string) bool { return Points(hand) >= Limit }

// CurrentPlayerID returns whose move it is, or "" if the game is over.
func (s *State) CurrentPlayerID() string {
	if _, over := s.Result(); over {
		return ""
	}
	if s.DealersTurn {
		return s.DealerID
	}
	return s.opponent(s.DealerID)
}

func (s *State) opponent(playerID string) string {
	if s.Players[0].ID == playerID {
		return s.Players[1].ID
	}
	return s.Players[0].ID
}

func (s *State) player(id string) *Player {
	return &s.Players[slices.IndexFunc(s.Players, func(p Player) bool { return p.ID == id })]
}

func (s *State) checkTurn(playerID string) error {
	if _, over := s.Result(); over {
		return apperr.New(apperr.WrongPhase, "The game is over")
	}
	if s.CurrentPlayerID() != playerID {
		return apperr.New(apperr.NotYourTurn, "It is not your turn")
	}
	return nil
}

// Take gives the player another card. Too many points end the deal.
func (s *State) Take(playerID string) error {
	if err := s.checkTurn(playerID); err != nil {
		return err
	}
	p := s.player(playerID)
	if IsComplete(p.Hand) {
		return apperr.New(apperr.HandComplete, "You have 21 or two aces and can only stop")
	}
	if len(s.Deck) == 0 { // impossible with a full deck: both hands would be over the limit long before
		return fmt.Errorf("twentyone: the deck is empty")
	}
	p.Hand, s.Deck = append(slices.Clone(p.Hand), s.Deck[0]), s.Deck[1:]
	if IsBust(p.Hand) {
		s.finishDeal(s.opponent(playerID))
	}
	return nil
}

// Stand ends the turn of the player: the dealer is next, and after the dealer the hands are compared. A turn never
// ends by itself, even with 21: that would tell the opponent about the hand.
func (s *State) Stand(playerID string) error {
	if err := s.checkTurn(playerID); err != nil {
		return err
	}
	if !s.DealersTurn {
		s.DealersTurn = true
		return nil
	}
	dealer, player := s.DealerID, s.opponent(s.DealerID)
	// Nobody is over the limit here, and two aces are the only 22
	if Points(s.player(player).Hand) > Points(s.player(dealer).Hand) {
		s.finishDeal(player)
	} else {
		s.finishDeal(dealer) // also if they are equal
	}
	return nil
}

// finishDeal counts the deal and starts the next one, in which the other player deals. After the last deal nobody
// has cards.
func (s *State) finishDeal(winnerID string) {
	s.LastDeal = &Deal{DealerID: s.DealerID, WinnerID: winnerID, Hands: map[string][]string{}}
	for i := range s.Players {
		s.LastDeal.Hands[s.Players[i].ID] = s.Players[i].Hand
		s.Players[i].Hand = nil
	}
	s.player(winnerID).Won++
	if _, over := s.Result(); over {
		s.Deck, s.DealersTurn = nil, false
		return
	}
	s.deal(s.opponent(s.DealerID))
}

// Result reports whether somebody has won enough deals. There are no draws.
func (s *State) Result() (loserID string, over bool) {
	for _, p := range s.Players {
		if p.Won >= DealsToWin {
			return s.opponent(p.ID), true
		}
	}
	return "", false
}
