// Package poker has the rules of no-limit Texas hold'em for two players. It knows nothing about the database and
// network.
//
// A game is as many hands as it takes to win all the chips of the opponent. The players deal in turn. The dealer puts
// the small blind, and acts first before the flop and second after it. The blinds rise with the number of the hand, so
// that a game cannot go on forever.
package poker

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/game/cards"
)

const (
	// StartingStack is how many chips a player has at the beginning.
	StartingStack = 1500
	// HandsPerLevel is how many hands are played before the blinds rise.
	HandsPerLevel = 5

	holeCards  = 2
	boardCards = 5
)

// smallBlinds by level; the big one is twice as large. With the last one the big blind is all the chips of the game:
// nobody has anything to decide, so the game ends whatever the players do.
var smallBlinds = []int{10, 15, 25, 50, 75, 100, 150, 200, 300, 500, 750, 1500}

// Blinds returns the blinds of a hand by its number, from 1.
func Blinds(hand int) (small, big int) {
	small = smallBlinds[min((hand-1)/HandsPerLevel, len(smallBlinds)-1)]
	return small, 2 * small
}

// NextLevel returns the first hand with higher blinds after this one, or 0 if they do not rise any more.
func NextLevel(hand int) int {
	level := (hand - 1) / HandsPerLevel
	if level >= len(smallBlinds)-1 {
		return 0
	}
	return (level+1)*HandsPerLevel + 1
}

// Player is a participant with their cards and chips.
type Player struct {
	ID    string   `json:"id"`
	Hand  []string `json:"hand,omitempty"`
	Stack int      `json:"stack"`         // without the bet
	Bet   int      `json:"bet,omitempty"` // in this round of betting
	// Acted is true when the player has moved in this round of betting. A blind is not a move
	Acted bool `json:"acted,omitempty"`
}

// FinishedHand is how a hand has ended.
type FinishedHand struct {
	Number   int      `json:"number"`
	DealerID string   `json:"dealer_id"`
	Board    []string `json:"board,omitempty"`
	Pot      int      `json:"pot"` // without a bet that nobody has called: its player has got it back
	// WinnerID is empty if the pot was divided
	WinnerID string `json:"winner_id,omitempty"`
	// Hands of the players. Without a showdown there are none: nobody may learn what they were
	Hands map[string][]string `json:"hands,omitempty"`
}

// State is everything the rules depend on. Its methods are the moves: they need neither a database nor a
// connection. A rejected move returns an *apperr.Error and changes nothing.
//
// It is stored as JSON. Fields may be added, but the present names must stay: games in progress have them.
type State struct {
	Players  []Player `json:"players"`
	DealerID string   `json:"dealer_id"`
	Number   int      `json:"number"`            // of this hand, from 1
	ToMove   string   `json:"to_move,omitempty"` // empty when the game is over
	Board    []string `json:"board,omitempty"`
	// Deck has only the cards that this hand still needs: the state is saved after every move
	Deck []string `json:"deck,omitempty"`
	Pot  int      `json:"pot,omitempty"` // of the earlier rounds of betting
	// Raise is the smallest raise allowed: as large as the last one, and at least a big blind
	Raise int `json:"raise,omitempty"`
	// LastHands are those that ended with the last move that has ended any, the latest at the end. There may be several:
	// when a blind takes all the chips of a player, a hand is played without a single move
	LastHands []FinishedHand `json:"last_hands,omitempty"`
}

// New starts a game with its first hand. Who deals first is random.
func New(playerIDs []string) (*State, error) {
	if len(playerIDs) != 2 {
		return nil, fmt.Errorf("poker: %d players, want 2", len(playerIDs))
	}
	s := &State{
		Players:  []Player{{ID: playerIDs[0], Stack: StartingStack}, {ID: playerIDs[1], Stack: StartingStack}},
		DealerID: playerIDs[rand.IntN(2)],
	}
	s.deal()
	return s, nil
}

// deal starts the next hand of the present dealer.
func (s *State) deal() {
	s.Number++
	deck := cards.NewDeck(ranks...)
	for i := range s.Players {
		s.Players[i].Hand, deck = slices.Clone(deck[:holeCards]), deck[holeCards:]
	}
	s.Board, s.Deck = nil, slices.Clone(deck[:boardCards])

	small, big := Blinds(s.Number)
	dealer, other := s.player(s.DealerID), s.opponent(s.DealerID)
	dealer.put(small)
	other.put(big)
	s.Raise, s.ToMove = big, dealer.ID
	// Whoever has nothing left, or nothing to call, has no choice
	if dealer.Stack == 0 || (other.Stack == 0 && other.Bet <= dealer.Bet) {
		s.endRound()
	}
}

// put moves chips from the stack to the bet, as many as there are.
func (p *Player) put(chips int) {
	chips = min(chips, p.Stack)
	p.Stack -= chips
	p.Bet += chips
}

func (s *State) player(id string) *Player {
	return &s.Players[slices.IndexFunc(s.Players, func(p Player) bool { return p.ID == id })]
}

func (s *State) opponent(id string) *Player {
	return &s.Players[slices.IndexFunc(s.Players, func(p Player) bool { return p.ID != id })]
}

// IsNewHand reports whether nobody has moved in this hand.
func (s *State) IsNewHand() bool {
	return s.ToMove != "" && len(s.Board) == 0 && !s.Players[0].Acted && !s.Players[1].Acted
}

// CurrentPlayerID returns whose move it is, or "" if the game is over.
func (s *State) CurrentPlayerID() string { return s.ToMove }

// Result reports whether somebody has lost all their chips. There are no draws.
func (s *State) Result() (loserID string, over bool) {
	if s.ToMove != "" { // a player who is all in may still win
		return "", false
	}
	for _, p := range s.Players {
		if p.Stack == 0 {
			return p.ID, true
		}
	}
	return "", false
}

func (s *State) checkTurn(playerID string) error {
	if s.ToMove == "" {
		return apperr.New(apperr.WrongPhase, "The game is over")
	}
	if s.ToMove != playerID {
		return apperr.New(apperr.NotYourTurn, "It is not your turn")
	}
	return nil
}

// ToCall returns how many chips the player to move needs to stay in the hand: 0 if they may check. It is not more than
// they have.
func (s *State) ToCall() int {
	if s.ToMove == "" {
		return 0
	}
	p := s.player(s.ToMove)
	return min(max(0, s.opponent(p.ID).Bet-p.Bet), p.Stack)
}

// RaiseLimits returns to how many chips the player to move may raise their bet in this round. ok is false if they
// may not. Nobody can bet more than the opponent is able to call; if that is less than the smallest raise, it is allowed.
func (s *State) RaiseLimits() (from, to int, ok bool) {
	if s.ToMove == "" {
		return 0, 0, false
	}
	p, o := s.player(s.ToMove), s.opponent(s.ToMove)
	to = min(p.Bet+p.Stack, o.Bet+o.Stack)
	if to <= max(p.Bet, o.Bet) {
		return 0, 0, false
	}
	return min(max(p.Bet, o.Bet)+s.Raise, to), to, true
}

// Fold gives the pot to the opponent.
func (s *State) Fold(playerID string) error {
	if err := s.checkTurn(playerID); err != nil {
		return err
	}
	s.LastHands = nil
	s.collectBets()
	s.finishHand(s.opponent(playerID).ID, false)
	return nil
}

// Check passes the move without a bet.
func (s *State) Check(playerID string) error {
	if err := s.checkTurn(playerID); err != nil {
		return err
	}
	if s.ToCall() > 0 {
		return apperr.New(apperr.CannotCheck, "There is a bet: call it, raise or fold")
	}
	s.pass(playerID)
	return nil
}

// Call makes the bet equal to the one of the opponent, or puts in all the chips if there are not enough of them.
func (s *State) Call(playerID string) error {
	if err := s.checkTurn(playerID); err != nil {
		return err
	}
	chips := s.ToCall()
	if chips == 0 {
		return apperr.New(apperr.NothingToCall, "There is no bet to call")
	}
	s.player(playerID).put(chips)
	s.pass(playerID)
	return nil
}

// RaiseTo makes the first bet of the round or raises the one of the opponent. bet is all that the player will have put
// in this round, see RaiseLimits.
func (s *State) RaiseTo(playerID string, bet int) error {
	if err := s.checkTurn(playerID); err != nil {
		return err
	}
	from, to, ok := s.RaiseLimits()
	switch {
	case !ok:
		return apperr.New(apperr.CannotRaise, "You cannot raise: call or fold")
	case bet < from:
		return apperr.With(apperr.RaiseTooSmall, apperr.Params{"min": from}, fmt.Sprintf("The smallest bet is %d", from))
	case bet > to:
		return apperr.With(apperr.RaiseTooLarge, apperr.Params{"max": to}, fmt.Sprintf("The largest bet is %d", to))
	}
	p, o := s.player(playerID), s.opponent(playerID)
	s.Raise = max(s.Raise, bet-max(p.Bet, o.Bet))
	p.put(bet - p.Bet)
	p.Acted, s.ToMove = true, o.ID
	return nil
}

// pass goes on after a check or a call: to the opponent, if they have not moved in this round and still can.
func (s *State) pass(playerID string) {
	p, o := s.player(playerID), s.opponent(playerID)
	p.Acted = true
	if !o.Acted && p.Stack > 0 && o.Stack > 0 {
		s.ToMove = o.ID
		return
	}
	before := s.LastHands
	s.LastHands = nil
	s.endRound()
	if s.LastHands == nil { // the hand goes on
		s.LastHands = before
	}
}

// collectBets puts the bets in the pot. What the opponent has not called goes back, so both have put in the same and
// there are no side pots.
func (s *State) collectBets() {
	called := min(s.Players[0].Bet, s.Players[1].Bet)
	for i := range s.Players {
		p := &s.Players[i]
		p.Stack += p.Bet - called
		p.Bet, p.Acted = 0, false
	}
	s.Pot += 2 * called
}

// endRound opens the next cards, or compares the hands after the last round. When somebody is all in, nobody can bet any
// more, and all the cards are opened at once.
func (s *State) endRound() {
	s.collectBets()
	allIn := s.Players[0].Stack == 0 || s.Players[1].Stack == 0
	for len(s.Deck) > 0 {
		opened := 1
		if len(s.Board) == 0 {
			opened = 3
		}
		s.Board, s.Deck = append(slices.Clone(s.Board), s.Deck[:opened]...), s.Deck[opened:]
		if !allIn {
			_, s.Raise = Blinds(s.Number)
			s.ToMove = s.opponent(s.DealerID).ID
			return
		}
	}
	s.finishHand(s.strongest(), true)
}

// strongest returns whose hand is better, or "" if they are equal.
func (s *State) strongest() string {
	first, second := &s.Players[0], &s.Players[1]
	result := Best(slices.Concat(first.Hand, s.Board)).Compare(Best(slices.Concat(second.Hand, s.Board)))
	switch {
	case result > 0:
		return first.ID
	case result < 0:
		return second.ID
	default:
		return ""
	}
}

// finishHand gives the pot to the winner, or divides it if there is none: it is always even. Then the other player
// deals the next hand, unless somebody has no chips left.
func (s *State) finishHand(winnerID string, showdown bool) {
	last := FinishedHand{Number: s.Number, DealerID: s.DealerID, Board: s.Board, Pot: s.Pot, WinnerID: winnerID}
	if showdown {
		last.Hands = map[string][]string{}
	}
	over := false
	for i := range s.Players {
		p := &s.Players[i]
		if showdown {
			last.Hands[p.ID] = p.Hand
		}
		switch winnerID {
		case p.ID:
			p.Stack += s.Pot
		case "":
			p.Stack += s.Pot / 2
		}
		p.Hand = nil
		over = over || p.Stack == 0
	}
	s.LastHands = append(s.LastHands, last)
	s.Pot, s.Board, s.Deck, s.Raise, s.ToMove = 0, nil, nil, 0, ""
	if over {
		return
	}
	s.DealerID = s.opponent(s.DealerID).ID
	s.deal()
}
