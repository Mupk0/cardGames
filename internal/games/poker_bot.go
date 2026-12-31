package games

import (
	"fmt"
	"math/rand/v2"

	"github.com/Mupk0/cardGames/internal/game/poker"
	"github.com/Mupk0/cardGames/internal/message"
)

const (
	// So many times the bot deals the unknown cards to see how good its hand is, which takes less than a millisecond
	botDeals = 1000
	// The part of the pot that a hand wins on average against any other one
	botBetsFrom   = 0.60
	botRaisesFrom = 0.70
	botPushesFrom = 0.55 // with few chips
	// With fewer big blinds than this the bot bets everything or nothing
	botShortStack = 8
	// A bet says that the hand of the opponent is better than an average one: so much is taken off for a bet of the pot
	botRespect = 0.12
	botBluffs  = 0.12 // how often
	// A bet that takes more than this part of the chips takes all of them
	botAllInFrom = 0.6
)

// BotMove compares how often its hand wins with the price of the call. Sometimes it bluffs, so its bets do not give
// its cards away.
func (pokerEngine) BotMove(view any) (message.Message, error) {
	state, ok := view.(*message.PokerState)
	if !ok {
		return nil, fmt.Errorf("poker: the bot cannot read %T", view)
	}
	if len(state.Hand) == 0 {
		return nil, fmt.Errorf("poker: the bot has no cards")
	}
	return pokerBotMove(state, poker.Equity(state.Hand, state.Board, botDeals), rand.Float64() < botBluffs, rand.Float64()), nil
}

// pokerBotMove chooses a move by the equity of the hand. size, from 0 to 1, is how large a bet is: a bluff must not
// differ from the others in it.
func pokerBotMove(state *message.PokerState, equity float64, bluff bool, size float64) message.Message {
	pot, highest := state.Pot, 0
	for _, bet := range state.Bets {
		pot += bet
		highest = max(highest, bet)
	}
	canRaise := state.RaiseMax > 0
	raise := func() message.Message {
		// From a half of the pot to the whole one, after the call
		amount := highest + int((0.5+size/2)*float64(pot+state.ToCall))
		amount = min(max(amount, state.RaiseMin), state.RaiseMax)
		if float64(amount) > botAllInFrom*float64(state.RaiseMax) {
			amount = state.RaiseMax
		}
		return message.Message{"type": message.TypePokerRaise, "amount": amount}
	}
	if canRaise && state.RaiseMax < botShortStack*state.BigBlind && equity >= botPushesFrom && float64(state.ToCall) < float64(state.RaiseMax)/2 {
		return message.Message{"type": message.TypePokerRaise, "amount": state.RaiseMax}
	}
	if state.ToCall == 0 {
		if canRaise && (equity >= botBetsFrom || bluff) {
			return raise()
		}
		return message.Message{"type": message.TypePokerCheck}
	}
	bet := float64(state.ToCall) / float64(max(1, pot-state.ToCall)) // of the bet, compared with the pot before it
	equity -= botRespect * min(1, bet)
	price := float64(state.ToCall) / float64(pot+state.ToCall)
	switch {
	case canRaise && equity >= botRaisesFrom:
		return raise()
	case equity >= price:
		return message.Message{"type": message.TypePokerCall}
	default:
		return message.Message{"type": message.TypePokerFold}
	}
}
