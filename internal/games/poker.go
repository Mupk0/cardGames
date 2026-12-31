package games

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Mupk0/cardGames/internal/game/poker"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/util"
)

// Poker is the kind of no-limit Texas hold'em for two players.
const Poker = "poker"

type pokerEngine struct{}

func (pokerEngine) TurnTime(setting time.Duration) time.Duration { return setting }

func (pokerEngine) New(playerIDs []string) (Position, error) {
	st, err := poker.New(playerIDs)
	if err != nil {
		return nil, err
	}
	return pokerPosition{st}, nil
}

func (pokerEngine) Decode(data []byte) (Position, error) {
	st := &poker.State{}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("poker: decode: %w", err)
	}
	if err := checkPoker(st); err != nil {
		return nil, fmt.Errorf("poker: wrong position: %w", err)
	}
	return pokerPosition{st}, nil
}

func checkPoker(st *poker.State) error {
	if len(st.Players) != 2 {
		return fmt.Errorf("%d players", len(st.Players))
	}
	isPlayer := func(id string) bool {
		return slices.ContainsFunc(st.Players, func(p poker.Player) bool { return p.ID == id })
	}
	if !isPlayer(st.DealerID) {
		return errors.New("the dealer is not a player")
	}
	if st.Number < 1 {
		return fmt.Errorf("hand %d", st.Number)
	}
	chips := []int{st.Pot, st.Raise}
	for _, p := range st.Players {
		chips = append(chips, p.Stack, p.Bet)
	}
	if slices.Min(chips) < 0 {
		return errors.New("negative chips")
	}
	for _, last := range st.LastHands {
		all := slices.Clone(last.Board)
		for id, hand := range last.Hands {
			if !isPlayer(id) {
				return errors.New("a shown hand is not of a player")
			}
			all = append(all, hand...)
		}
		if err := util.ValidateCards(all); err != nil {
			return err
		}
	}
	if _, over := st.Result(); over {
		return nil // nobody has cards
	}
	if !isPlayer(st.ToMove) {
		return errors.New("the one to move is not a player")
	}
	if len(st.Players[0].Hand) != 2 || len(st.Players[1].Hand) != 2 || len(st.Board)+len(st.Deck) != 5 {
		return errors.New("wrong numbers of cards")
	}
	all := slices.Concat(st.Players[0].Hand, st.Players[1].Hand, st.Board, st.Deck)
	if err := util.ValidateCards(all); err != nil {
		return err
	}
	slices.Sort(all)
	if len(slices.Compact(all)) != 9 {
		return errors.New("a card is in two places")
	}
	return nil
}

type pokerPosition struct{ st *poker.State }

func (p pokerPosition) MarshalJSON() ([]byte, error) { return json.Marshal(p.st) }

func (p pokerPosition) CurrentPlayer() string { return p.st.CurrentPlayerID() }

func (p pokerPosition) Move(playerID string, command message.Message) (Effect, error) {
	var err error
	switch command.Type() {
	case message.TypePokerFold:
		err = p.st.Fold(playerID)
	case message.TypePokerCheck:
		err = p.st.Check(playerID)
	case message.TypePokerCall:
		err = p.st.Call(playerID)
	case message.TypePokerRaise:
		err = p.st.RaiseTo(playerID, command.Int("amount"))
	default:
		err = wrongGame(command)
	}
	if err != nil {
		return Effect{}, err
	}
	return Effect{Played: true, RestartTurn: true}, nil
}

// Timeout checks, or folds if there is a bet: it never spends the chips of the player.
func (p pokerPosition) Timeout() (Effect, message.TurnMissed, error) {
	missed := message.TurnMissed{Action: message.MissedActionCheck, Cards: []string{}}
	move := p.st.Check
	if p.st.ToCall() > 0 {
		missed.Action, move = message.MissedActionFold, p.st.Fold
	}
	if err := move(p.st.CurrentPlayerID()); err != nil {
		return Effect{}, message.TurnMissed{}, err
	}
	return Effect{RestartTurn: true}, missed, nil
}

func (p pokerPosition) Result() (loserID, reason string, over bool) {
	loserID, over = p.st.Result()
	return loserID, message.FinishReasonChips, over
}

// HasNews is true at the start of a hand after a showdown. After a fold there is nothing to look at.
func (p pokerPosition) HasNews() bool {
	return p.st.IsNewHand() && slices.ContainsFunc(p.st.LastHands, func(last poker.FinishedHand) bool { return last.Hands != nil })
}

func pokerCombination(cards ...[]string) message.PokerCombination {
	best := poker.Best(slices.Concat(cards...))
	return message.PokerCombination{Category: best.Category.String(), Cards: best.Cards}
}

// View never has the cards of the opponent before a showdown, also after a fold, nor those that will be opened.
func (p pokerPosition) View(viewerID string, table Table) any {
	msg := &message.PokerState{
		Type:       message.TypePokerState,
		TableState: table.State(),
		Hand:       []string{},
		Board:      append([]string{}, p.st.Board...),
		Number:     p.st.Number,
		DealerID:   p.st.DealerID,
		NextLevel:  poker.NextLevel(p.st.Number),
		Stacks:     make(map[string]int, len(p.st.Players)),
		Bets:       make(map[string]int, len(p.st.Players)),
		Pot:        p.st.Pot,
		LastHands:  []message.FinishedPokerHand{},
	}
	if viewerID == "" {
		msg.Type = message.TypePokerWatchState
	}
	msg.SmallBlind, msg.BigBlind = poker.Blinds(p.st.Number)
	if msg.NextLevel > 0 {
		msg.NextSmallBlind, msg.NextBigBlind = poker.Blinds(msg.NextLevel)
	}
	if !table.Finished {
		msg.ToCall = p.st.ToCall()
		msg.RaiseMin, msg.RaiseMax, _ = p.st.RaiseLimits()
	}
	for _, player := range p.st.Players {
		msg.Stacks[player.ID], msg.Bets[player.ID] = player.Stack, player.Bet
		if player.ID == viewerID && len(player.Hand) > 0 {
			msg.Hand = append(msg.Hand, player.Hand...)
			combination := pokerCombination(player.Hand, p.st.Board)
			msg.Combination = &combination
		}
		for i := range msg.Players {
			if msg.Players[i].ID == player.ID {
				msg.Players[i].HandSize = len(player.Hand)
			}
		}
	}
	for _, last := range p.st.LastHands {
		finished := message.FinishedPokerHand{
			Number: last.Number, DealerID: last.DealerID, Board: append([]string{}, last.Board...),
			Pot: last.Pot, WinnerID: last.WinnerID, Hands: []message.ShownPokerHand{},
		}
		for _, player := range p.st.Players {
			if hand, shown := last.Hands[player.ID]; shown {
				finished.Hands = append(finished.Hands, message.ShownPokerHand{
					PlayerID: player.ID, Cards: hand, Combination: pokerCombination(hand, last.Board),
				})
			}
		}
		msg.LastHands = append(msg.LastHands, finished)
	}
	return msg
}
