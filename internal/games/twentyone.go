package games

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Mupk0/cardGames/internal/game/twentyone"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/util"
)

// TwentyOne is the kind of Twenty-one ("Ochko") for two players.
const TwentyOne = "twenty_one"

const (
	// The bot takes cards while it has fewer points. In a simulation no other limits won noticeably more deals.
	botStandsWith       = 16
	botDealerStandsWith = 17
)

type twentyOneEngine struct{}

func (twentyOneEngine) TurnTime(setting time.Duration) time.Duration { return quickTurn(setting) }

func (twentyOneEngine) New(playerIDs []string) (Position, error) {
	st, err := twentyone.New(playerIDs)
	if err != nil {
		return nil, err
	}
	return twentyOnePosition{st}, nil
}

func (twentyOneEngine) Decode(data []byte) (Position, error) {
	st := &twentyone.State{}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("twentyone: decode: %w", err)
	}
	if err := checkTwentyOne(st); err != nil {
		return nil, fmt.Errorf("twentyone: wrong position: %w", err)
	}
	return twentyOnePosition{st}, nil
}

func checkTwentyOne(st *twentyone.State) error {
	if len(st.Players) != 2 {
		return fmt.Errorf("%d players", len(st.Players))
	}
	if !slices.ContainsFunc(st.Players, func(p twentyone.Player) bool { return p.ID == st.DealerID }) {
		return errors.New("the dealer is not a player")
	}
	cards := slices.Clone(st.Deck)
	for _, p := range st.Players {
		cards = append(cards, p.Hand...)
	}
	if st.LastDeal != nil {
		for _, hand := range st.LastDeal.Hands {
			cards = append(cards, hand...)
		}
	}
	return util.ValidateCards(cards)
}

// BotMove takes cards up to a limit.
func (twentyOneEngine) BotMove(view any) (message.Message, error) {
	state, ok := view.(*message.TwentyOneState)
	if !ok {
		return nil, fmt.Errorf("twentyone: the bot cannot read %T", view)
	}
	limit := botStandsWith
	if state.CurrentPlayer == state.DealerID {
		limit = botDealerStandsWith
	}
	if state.Points < limit {
		return message.Message{"type": message.TypeTakeCard}, nil
	}
	return message.Message{"type": message.TypeStand}, nil
}

type twentyOnePosition struct{ st *twentyone.State }

func (p twentyOnePosition) MarshalJSON() ([]byte, error) { return json.Marshal(p.st) }

func (p twentyOnePosition) CurrentPlayer() string { return p.st.CurrentPlayerID() }

// Move gives a full turn after every card: there cannot be many of them.
func (p twentyOnePosition) Move(playerID string, command message.Message) (Effect, error) {
	var err error
	switch command.Type() {
	case message.TypeTakeCard:
		err = p.st.Take(playerID)
	case message.TypeStand:
		err = p.st.Stand(playerID)
	default:
		err = wrongGame(command)
	}
	if err != nil {
		return Effect{}, err
	}
	return Effect{Played: true, RestartTurn: true}, nil
}

// Timeout takes no more cards.
func (p twentyOnePosition) Timeout() (Effect, message.TurnMissed, error) {
	if err := p.st.Stand(p.st.CurrentPlayerID()); err != nil {
		return Effect{}, message.TurnMissed{}, err
	}
	return Effect{RestartTurn: true}, message.TurnMissed{Action: message.MissedActionStand, Cards: []string{}}, nil
}

func (p twentyOnePosition) Result() (loserID, reason string, over bool) {
	loserID, over = p.st.Result()
	return loserID, message.FinishReasonDeals, over
}

// HasNews is true at the start of a deal, when the last one is shown.
func (p twentyOnePosition) HasNews() bool { return p.st.LastDeal != nil && p.st.IsNewDeal() }

// View never has the cards of the opponent, nor anything that follows from them, before the deal is finished.
func (p twentyOnePosition) View(viewerID string, table Table) any {
	msg := &message.TwentyOneState{
		Type:       message.TypeTwentyOneState,
		TableState: table.State(),
		Hand:       []string{},
		DealerID:   p.st.DealerID,
		Deal:       p.st.Number,
		Stopped:    []string{},
		Won:        make(map[string]int, len(p.st.Players)),
		DealsToWin: twentyone.DealsToWin,
	}
	if viewerID == "" {
		msg.Type = message.TypeTwentyOneWatchState
	}
	for _, player := range p.st.Players {
		msg.Won[player.ID] = player.Won
		if player.Stopped {
			msg.Stopped = append(msg.Stopped, player.ID)
		}
		if player.ID == viewerID {
			msg.Hand = append(msg.Hand, player.Hand...)
			msg.Points = twentyone.Points(player.Hand)
		}
		for i := range msg.Players {
			if msg.Players[i].ID == player.ID {
				msg.Players[i].HandSize = len(player.Hand)
			}
		}
	}
	if last := p.st.LastDeal; last != nil {
		msg.LastDeal = &message.FinishedDeal{DealerID: last.DealerID, WinnerID: last.WinnerID}
		for _, player := range p.st.Players {
			hand := last.Hands[player.ID]
			msg.LastDeal.Hands = append(msg.LastDeal.Hands, message.DealHand{PlayerID: player.ID, Cards: hand, Points: twentyone.Points(hand)})
		}
	}
	return msg
}
