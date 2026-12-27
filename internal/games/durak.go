package games

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/game/durak"
	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/util"
)

// Durak is the kind of the usual Durak for two players.
const Durak = "durak"

type durakEngine struct{}

func (durakEngine) New(playerIDs []string) (Position, error) {
	st, err := durak.New(playerIDs)
	if err != nil {
		return nil, err
	}
	return durakPosition{st}, nil
}

func (durakEngine) Decode(data []byte) (Position, error) {
	st := &durak.State{}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("durak: decode: %w", err)
	}
	if err := checkDurak(st); err != nil {
		return nil, fmt.Errorf("durak: wrong position: %w", err)
	}
	if st.Table == nil {
		st.Table = make(map[string]string)
	}
	return durakPosition{st}, nil
}

func checkDurak(st *durak.State) error {
	if len(st.Players) != 2 {
		return fmt.Errorf("%d players", len(st.Players))
	}
	for _, id := range []string{st.AttackerID, st.DefenderID} {
		if !slices.ContainsFunc(st.Players, func(p durak.Player) bool { return p.ID == id }) {
			return errors.New("the attacker or the defender is not a player")
		}
	}
	if !st.Phase.IsValid() {
		return fmt.Errorf("phase %q", st.Phase)
	}
	cards := slices.Concat([]string{st.TrumpCard}, st.Deck, st.Pending, st.Discarded)
	for _, p := range st.Players {
		cards = append(cards, p.Hand...)
	}
	for attackCard, defence := range st.Table {
		cards = append(cards, attackCard)
		if defence != "" {
			cards = append(cards, defence)
		}
	}
	for _, chosen := range []map[string]string{st.Defence, st.LastTable} {
		for attackCard, defence := range chosen {
			cards = append(cards, attackCard, defence)
		}
	}
	for _, card := range []string{st.LastAttack, st.LastDefence} {
		if card != "" {
			cards = append(cards, card)
		}
	}
	return util.ValidateCards(cards)
}

type durakPosition struct{ st *durak.State }

func (p durakPosition) MarshalJSON() ([]byte, error) { return json.Marshal(p.st) }

func (p durakPosition) CurrentPlayer() string { return p.st.CurrentPlayerID() }

func (p durakPosition) Move(playerID string, command message.Message) (Effect, error) {
	restart := p.watchTurn()
	played, private := true, false
	var err error
	switch command.Type() {
	case message.TypePlayCard:
		card := command.String("card")
		if card == "" {
			return Effect{}, apperr.New(apperr.InvalidRequest, "Invalid card: card field is required")
		}
		// Selecting an attack card is not a turn: otherwise a player could stall the game forever
		played = p.st.Phase != durak.PhaseAttack
		_, err = p.st.PlayCard(playerID, card, command.String("attack_card"))
	case message.TypeSelectDefence:
		played, private = false, true
		err = p.st.SelectDefence(playerID, command.String("card"), command.String("attack_card"))
	case message.TypeUnselectCard:
		played, private = false, p.st.Phase == durak.PhaseDefend
		err = p.st.UnselectCard(playerID, command.String("card"))
	case message.TypeEndTurn:
		err = p.st.EndTurn(playerID)
	case message.TypePickup:
		err = p.st.Pickup(playerID)
	default:
		err = apperr.New(apperr.InvalidRequest, fmt.Sprintf("%q is not a move in this game", command.Type()))
	}
	if err != nil {
		return Effect{}, err
	}
	return Effect{Played: played, RestartTurn: restart(), Private: private}, nil
}

// watchTurn returns a function that reports whether the player to move now must get a full turn. So must the
// next player, and the defender when a card is thrown in.
func (p durakPosition) watchTurn() (restart func() bool) {
	player, round, attack := p.st.CurrentPlayerID(), p.st.Round, len(p.st.Table)
	return func() bool {
		return p.st.CurrentPlayerID() != player || p.st.Round != round || len(p.st.Table) > attack
	}
}

// Timeout attacks with the selected cards or the lowest one, ends the round after a defence, beats with the chosen
// cards if there are enough of them, or picks up.
func (p durakPosition) Timeout() (Effect, message.TurnMissed, error) {
	restart := p.watchTurn()
	missed := message.TurnMissed{Action: message.MissedActionPickup, Cards: []string{}}
	var err error
	if p.st.Phase == durak.PhaseAttack {
		before := maps.Clone(p.st.Table)
		err = p.st.AttackOnTimeout()
		missed.Action = message.MissedActionEndRound
		for _, card := range slices.Sorted(maps.Keys(p.st.Table)) {
			if _, old := before[card]; !old {
				missed.Action = message.MissedActionAttack
				missed.Cards = append(missed.Cards, card)
			}
		}
	} else {
		var played []string
		if played, err = p.st.DefendOnTimeout(); len(played) > 0 {
			missed.Action, missed.Cards = message.MissedActionDefend, played
		}
	}
	if err != nil {
		return Effect{}, message.TurnMissed{}, err
	}
	return Effect{RestartTurn: restart()}, missed, nil
}

func (p durakPosition) Result() (loserID, reason string, over bool) {
	loserID, over = p.st.Result()
	return loserID, message.FinishReasonCards, over
}

func (p durakPosition) View(viewerID string, table Table) any {
	msg := &message.GameState{
		Type:            message.TypeGameState,
		GameID:          table.GameID,
		Hand:            []string{},
		Round:           p.st.Round,
		CurrentPlayer:   table.CurrentPlayer,
		Phase:           durak.PhaseFinished.String(),
		TrumpCard:       p.st.TrumpCard,
		DeckSize:        len(p.st.Deck),
		TableCards:      map[string]string{},
		PendingAttacks:  []string{},
		PendingDefence:  map[string]string{},
		Players:         slices.Clone(table.Players),
		Finished:        table.Finished,
		Winner:          table.LoserID,
		FinishReason:    table.FinishReason,
		ElapsedTime:     table.ElapsedTime,
		TurnElapsedTime: table.TurnElapsedTime,
		TurnTimeout:     table.TurnTimeout,
		MissedTurns:     table.MissedTurns,
		MaxMissedTurns:  table.MaxMissedTurns,
	}
	if viewerID == "" {
		msg.Type = message.TypeWatchState
	}
	for _, player := range p.st.Players {
		if player.ID == viewerID {
			msg.Hand = append(msg.Hand, player.Hand...)
		}
		for i := range msg.Players {
			if msg.Players[i].ID == player.ID {
				msg.Players[i].HandSize = len(player.Hand)
			}
		}
	}
	// A finished game has it too: the last move is shown to the players
	if p.st.LastAttack != "" && p.st.LastDefence != "" {
		msg.LastDefendedPair = &message.DefendedPair{AttackCard: p.st.LastAttack, DefendCard: p.st.LastDefence}
	}
	if len(p.st.Table) == 0 {
		msg.LastTable = p.st.LastTable
	}
	if table.Finished {
		return msg
	}

	msg.AttackerID, msg.DefenderID = p.st.AttackerID, p.st.DefenderID
	msg.Phase = p.st.Phase.String()
	// That the defender has nothing to beat with says something about their hand, so only they learn it
	if p.st.Phase == durak.PhasePickup && viewerID != p.st.DefenderID {
		msg.Phase = durak.PhaseDefend.String()
	}
	maps.Copy(msg.TableCards, p.st.Table)
	// The others see only the number of the selected cards until the attacker ends the turn
	msg.PendingAttacksCount = len(p.st.Pending)
	if viewerID == p.st.AttackerID {
		msg.PendingAttacks = append(msg.PendingAttacks, p.st.Pending...)
	}
	// The others do not learn about these at all: they say something about the hand
	if viewerID == p.st.DefenderID {
		maps.Copy(msg.PendingDefence, p.st.Defence)
	}
	return msg
}
