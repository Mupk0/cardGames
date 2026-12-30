package games

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/Mupk0/cardGames/internal/game/cards"
	"github.com/Mupk0/cardGames/internal/game/durak"
	"github.com/Mupk0/cardGames/internal/message"
)

const (
	// The bot keeps better cards than these while there is something to draw
	botThrowsUpTo   = "10" // thrown in after the first card of an attack
	botTrumpsUpTo   = "J"  // spent on a card that is not a trump
	botPicksUpUntil = 2    // cards on the table: it does not take more to save a trump
)

// BotMove attacks with the lowest cards and beats with the cheapest ones. It does not remember the cards that
// have left the game.
func (durakEngine) BotMove(view any) (message.Message, error) {
	state, ok := view.(*message.GameState)
	if !ok {
		return nil, fmt.Errorf("durak: the bot cannot read %T", view)
	}
	b := durakBot{GameState: state, trump: cards.Suit(state.TrumpCard)}
	switch state.Phase {
	case durak.PhaseAttack.String():
		if card := b.attackCard(); card != "" {
			return message.Message{"type": message.TypePlayCard, "card": card}, nil
		}
		return message.Message{"type": message.TypeEndTurn}, nil
	case durak.PhaseDefend.String():
		if attackCard, card := b.defence(); card != "" {
			return message.Message{"type": message.TypePlayCard, "card": card, "attack_card": attackCard}, nil
		}
		return message.Message{"type": message.TypePickup}, nil
	case durak.PhasePickup.String():
		return message.Message{"type": message.TypePickup}, nil
	default:
		return nil, fmt.Errorf("durak: no move for the bot in the phase %q", state.Phase)
	}
}

// durakBot chooses a move from the same message that a player in its place would get.
type durakBot struct {
	*message.GameState
	trump string
}

func (b durakBot) isTrump(card string) bool { return durak.IsTrump(card, b.trump) }

// compare orders cards from the cheapest one. The order is always the same, so the bot does not change its mind.
func (b durakBot) compare(x, y string) int {
	value := func(card string) int {
		v := durak.RankOrder[cards.Rank(card)]
		if b.isTrump(card) {
			v += 100
		}
		return v
	}
	return cmp.Or(cmp.Compare(value(x), value(y)), cmp.Compare(x, y))
}

func higher(card, rank string) bool {
	return durak.RankOrder[cards.Rank(card)] > durak.RankOrder[rank]
}

// attackCard returns the next card to select, or "" if the turn should end.
func (b durakBot) attackCard() string {
	var free []string // not selected yet
	for _, card := range b.Hand {
		if !slices.Contains(b.PendingAttacks, card) {
			free = append(free, card)
		}
	}
	slices.SortFunc(free, b.compare)
	if len(free) == 0 {
		return ""
	}
	if len(b.TableCards) == 0 && len(b.PendingAttacks) == 0 {
		return free[0]
	}
	if len(b.TableCards)+len(b.PendingAttacks) >= durak.MaxAttackCards || len(b.PendingAttacks) >= b.defenderCards() {
		return ""
	}
	ranks := make(map[string]bool)
	for _, card := range b.PendingAttacks {
		ranks[cards.Rank(card)] = true
	}
	for attackCard, defence := range b.TableCards {
		ranks[cards.Rank(attackCard)], ranks[cards.Rank(defence)] = true, true
	}
	for _, card := range free {
		if ranks[cards.Rank(card)] && b.worthThrowing(card, free[0]) {
			return card
		}
	}
	return ""
}

func (b durakBot) worthThrowing(card, cheapest string) bool {
	if b.DeckSize > 0 {
		return !b.isTrump(card) && !higher(card, botThrowsUpTo)
	}
	return !b.isTrump(card) || b.isTrump(cheapest) // trumps go last
}

func (b durakBot) defenderCards() int {
	for _, p := range b.Players {
		if p.ID == b.DefenderID {
			return p.HandSize
		}
	}
	return 0
}

// defence returns a pair to play, or "" if the cards should be picked up: when not all of them can be beaten, or
// when that costs too much.
func (b durakBot) defence() (attackCard, card string) {
	var attacks []string
	onTable := 0
	for _, a := range slices.Sorted(maps.Keys(b.TableCards)) {
		onTable++
		if b.TableCards[a] == "" {
			attacks = append(attacks, a)
		} else {
			onTable++
		}
	}
	// The hardest ones first: they have the least choice, so if this order fails, any other does too
	slices.SortFunc(attacks, func(x, y string) int { return b.compare(y, x) })
	hand := slices.SortedFunc(slices.Values(b.Hand), b.compare)
	for _, a := range attacks {
		i := slices.IndexFunc(hand, func(c string) bool { return durak.CanBeat(a, c, b.trump) })
		if i < 0 {
			return "", ""
		}
		c := hand[i]
		if b.DeckSize > 0 && onTable <= botPicksUpUntil && b.isTrump(c) && !b.isTrump(a) && higher(c, botTrumpsUpTo) {
			return "", ""
		}
		if card == "" {
			attackCard, card = a, c
		}
		hand = slices.Delete(hand, i, i+1)
	}
	return attackCard, card
}
