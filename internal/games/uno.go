package games

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Mupk0/cardGames/internal/game/uno"
	"github.com/Mupk0/cardGames/internal/message"
)

// Uno is the kind of Uno for two players.
const Uno = "uno"

// botHurriesFrom is how many cards the opponent has when the bot begins to play its strongest cards.
const botHurriesFrom = 2

type unoEngine struct{}

func (unoEngine) TurnTime(setting time.Duration) time.Duration { return quickTurn(setting) }

func (unoEngine) New(playerIDs []string) (Position, error) {
	st, err := uno.New(playerIDs)
	if err != nil {
		return nil, err
	}
	return unoPosition{st}, nil
}

func (unoEngine) Decode(data []byte) (Position, error) {
	st := &uno.State{}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("uno: decode: %w", err)
	}
	if err := checkUno(st); err != nil {
		return nil, fmt.Errorf("uno: wrong position: %w", err)
	}
	return unoPosition{st}, nil
}

func checkUno(st *uno.State) error {
	if len(st.Players) != 2 {
		return fmt.Errorf("%d players", len(st.Players))
	}
	mover := slices.IndexFunc(st.Players, func(p uno.Player) bool { return p.ID == st.PlayerID })
	if mover < 0 {
		return errors.New("the one to move is not a player")
	}
	if len(st.Played) == 0 {
		return errors.New("no card on the table")
	}
	if !uno.IsColor(st.Color) {
		return fmt.Errorf("color %q", st.Color)
	}
	if st.Drawn != "" && !slices.Contains(st.Players[mover].Hand, st.Drawn) {
		return errors.New("the drawn card is not in the hand")
	}
	// Every card is somewhere, and only once
	cards, want := slices.Concat(st.Players[0].Hand, st.Players[1].Hand, st.Deck, st.Played), uno.NewDeck()
	slices.Sort(cards)
	slices.Sort(want)
	if !slices.Equal(cards, want) {
		return errors.New("the cards are not a full deck")
	}
	return nil
}

// BotMove plays the cards that keep the turn first, and saves the black ones until the opponent is about to win.
func (unoEngine) BotMove(view any) (message.Message, error) {
	state, ok := view.(*message.UnoState)
	if !ok {
		return nil, fmt.Errorf("uno: the bot cannot read %T", view)
	}
	ofColor := map[string]int{}
	for _, card := range state.Hand {
		ofColor[uno.Color(card)]++
	}
	hurry := slices.ContainsFunc(state.Players, func(p message.Player) bool {
		return p.ID != state.CurrentPlayer && p.HandSize <= botHurriesFrom
	})
	mayPlayFour := uno.MayPlayFour(state.Hand, state.Color)
	var fitting []string
	for _, card := range state.Hand {
		if uno.Fits(card, state.TopCard, state.Color) && (uno.Value(card) != uno.WildFour || mayPlayFour) &&
			(state.DrawnCard == "" || card == state.DrawnCard) {
			fitting = append(fitting, card)
		}
	}
	if len(fitting) == 0 {
		if state.DrawnCard != "" {
			return message.Message{"type": message.TypeUnoPass}, nil
		}
		return message.Message{"type": message.TypeUnoDraw}, nil
	}
	card := slices.MinFunc(fitting, func(x, y string) int {
		return cmp.Or(
			cmp.Compare(botUnoOrder(x, hurry), botUnoOrder(y, hurry)),
			cmp.Compare(ofColor[uno.Color(y)], ofColor[uno.Color(x)]), // the color that it has more of
			cmp.Compare(x, y),
		)
	})
	command := message.Message{"type": message.TypeUnoPlay, "card": card}
	if uno.Color(card) == "" {
		best := uno.Colors[:1]
		for _, color := range uno.Colors {
			if ofColor[string(color)] > ofColor[best] {
				best = string(color)
			}
		}
		command["color"] = best
	}
	return command, nil
}

// botUnoOrder returns when the bot plays the card: the smallest number goes first.
func botUnoOrder(card string, hurry bool) int {
	switch uno.Value(card) {
	case uno.WildFour:
		if hurry {
			return 0
		}
		return 5
	case uno.DrawTwo:
		return 1
	case uno.Skip, uno.Reverse:
		return 2
	case uno.Wild:
		return 4
	default:
		return 3
	}
}

type unoPosition struct{ st *uno.State }

func (p unoPosition) MarshalJSON() ([]byte, error) { return json.Marshal(p.st) }

func (p unoPosition) CurrentPlayer() string { return p.st.CurrentPlayerID() }

// Move gives a full turn after every command: a player can draw only once in a turn. Drawing counts as a turn too, so
// the bot shows the drawn card a moment before it plays it.
func (p unoPosition) Move(playerID string, command message.Message) (Effect, error) {
	var err error
	switch command.Type() {
	case message.TypeUnoPlay:
		err = p.st.Play(playerID, command.String("card"), command.String("color"))
	case message.TypeUnoDraw:
		err = p.st.Draw(playerID)
	case message.TypeUnoPass:
		err = p.st.Pass(playerID)
	default:
		err = wrongGame(command)
	}
	if err != nil {
		return Effect{}, err
	}
	return Effect{Played: true, RestartTurn: true}, nil
}

// Timeout draws a card, unless the player has done it, and ends the turn.
func (p unoPosition) Timeout() (Effect, message.TurnMissed, error) {
	playerID := p.st.CurrentPlayerID()
	missed := message.TurnMissed{Action: message.MissedActionPass, Cards: []string{}}
	if p.st.Drawn == "" {
		before := p.hand(playerID)
		if err := p.st.Draw(playerID); err != nil {
			return Effect{}, missed, err
		}
		if drawn := p.hand(playerID)[len(before):]; len(drawn) > 0 {
			missed.Action, missed.Cards = message.MissedActionDraw, drawn
		}
	}
	if p.st.Drawn != "" {
		if err := p.st.Pass(playerID); err != nil {
			return Effect{}, missed, err
		}
	}
	return Effect{RestartTurn: true}, missed, nil
}

func (p unoPosition) hand(playerID string) []string {
	for _, player := range p.st.Players {
		if player.ID == playerID {
			return player.Hand
		}
	}
	return nil
}

func (p unoPosition) Result() (loserID, reason string, over bool) {
	loserID, over = p.st.Result()
	return loserID, message.FinishReasonCards, over
}

func (p unoPosition) HasNews() bool { return false }

// View has neither the cards of the opponent nor the one that they have just drawn and may play.
func (p unoPosition) View(viewerID string, table Table) any {
	msg := &message.UnoState{
		Type:       message.TypeUnoState,
		TableState: table.State(),
		Hand:       append([]string{}, p.hand(viewerID)...),
		TopCard:    p.st.Top(),
		Color:      p.st.Color,
		DeckSize:   len(p.st.Deck),
	}
	if viewerID == "" {
		msg.Type = message.TypeUnoWatchState
	}
	if viewerID == p.st.PlayerID {
		msg.DrawnCard = p.st.Drawn
	}
	for i := range msg.Players {
		msg.Players[i].HandSize = len(p.hand(msg.Players[i].ID))
	}
	return msg
}
