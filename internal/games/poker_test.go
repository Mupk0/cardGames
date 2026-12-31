package games

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/game/poker"
	"github.com/Mupk0/cardGames/internal/message"
)

// ann has a pair of aces after the flop, and bob has bet 100 into a pot of 200. The hand before was won at a showdown,
// and the one before it by a fold.
const savedPoker = `{"players":[{"id":"ann","hand":["AH","KD"],"stack":1400},{"id":"bob","hand":["QS","QC"],"stack":1300,"bet":100,"acted":true}],` +
	`"dealer_id":"ann","number":7,"to_move":"ann","board":["AS","7C","2D"],"deck":["9H","9D"],"pot":200,"raise":100,` +
	`"last_hands":[{"number":5,"dealer_id":"ann","board":["3C","4C","5C"],"pot":40,"winner_id":"bob"},` +
	`{"number":6,"dealer_id":"bob","board":["JH","JD","8S","6S","2H"],"pot":60,"hands":{"ann":["10H","4S"],"bob":["10D","3S"]}}]}`

func decodePoker(t *testing.T, data string) pokerPosition {
	t.Helper()
	p, err := All().Decode(Poker, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return p.(pokerPosition)
}

func pokerTable() Table { return Table{Players: []message.Player{{ID: ann}, {ID: bob}}} }

func TestPokerView(t *testing.T) {
	p := decodePoker(t, savedPoker)
	view := p.View(ann, pokerTable()).(*message.PokerState)
	want := &message.PokerState{
		Type:        message.TypePokerState,
		TableState:  message.TableState{Players: []message.Player{{ID: ann, HandSize: 2}, {ID: bob, HandSize: 2}}},
		Hand:        []string{"AH", "KD"},
		Combination: &message.PokerCombination{Category: message.PokerCategoryPair, Cards: []string{"AH", "AS", "KD", "7C", "2D"}},
		Board:       []string{"AS", "7C", "2D"},
		Number:      7, DealerID: ann, SmallBlind: 15, BigBlind: 30, NextLevel: 11, NextSmallBlind: 25, NextBigBlind: 50,
		Stacks: map[string]int{ann: 1400, bob: 1300}, Bets: map[string]int{ann: 0, bob: 100}, Pot: 200,
		ToCall: 100, RaiseMin: 200, RaiseMax: 1400,
		LastHands: []message.FinishedPokerHand{
			{Number: 5, DealerID: ann, Board: []string{"3C", "4C", "5C"}, Pot: 40, WinnerID: bob, Hands: []message.ShownPokerHand{}},
			{Number: 6, DealerID: bob, Board: []string{"JH", "JD", "8S", "6S", "2H"}, Pot: 60, Hands: []message.ShownPokerHand{
				{PlayerID: ann, Cards: []string{"10H", "4S"}, Combination: message.PokerCombination{Category: "pair", Cards: []string{"JD", "JH", "10H", "8S", "6S"}}},
				{PlayerID: bob, Cards: []string{"10D", "3S"}, Combination: message.PokerCombination{Category: "pair", Cards: []string{"JD", "JH", "10D", "8S", "6S"}}},
			}},
		},
	}
	if !reflect.DeepEqual(view, want) {
		t.Errorf("view = %+v\nwant   %+v", view, want)
	}

	// The game has ended by something else than a move
	table := pokerTable()
	table.Finished = true
	if view := p.View(ann, table).(*message.PokerState); view.ToCall != 0 || view.RaiseMin != 0 || view.RaiseMax != 0 {
		t.Errorf("moves in a finished game: %+v", view)
	}
}

// Every category of the rules has its name in the messages.
func TestPokerCategories(t *testing.T) {
	names := []string{
		message.PokerCategoryHighCard, message.PokerCategoryPair, message.PokerCategoryTwoPairs, message.PokerCategoryThreeOfAKind,
		message.PokerCategoryStraight, message.PokerCategoryFlush, message.PokerCategoryFullHouse, message.PokerCategoryFourOfAKind,
		message.PokerCategoryStraightFlush,
	}
	for i, name := range names {
		if got := poker.Category(i).String(); got != name {
			t.Errorf("%q, want %q", got, name)
		}
	}
}

// Nobody learns the cards of others, what their hand is worth, or the cards that will be opened.
func TestPokerHidesSecrets(t *testing.T) {
	for viewer, secrets := range map[string]string{ann: "QS QC 9H 9D", bob: "AH KD 9H 9D", "": "AH KD QS QC 9H 9D"} {
		view := decodePoker(t, savedPoker).View(viewer, pokerTable()).(*message.PokerState)
		data, err := json.Marshal(view)
		if err != nil {
			t.Fatal(err)
		}
		for _, card := range strings.Fields(secrets) {
			if strings.Contains(string(data), `"`+card+`"`) {
				t.Errorf("viewer %q sees %s: %s", viewer, card, data)
			}
		}
		if viewer == "" && (view.Type != message.TypePokerWatchState || view.Combination != nil || len(view.Hand) != 0) {
			t.Errorf("the watcher gets %s", data)
		}
	}

	// A folded hand stays unknown to everybody, and so does the one that has won
	p := decodePoker(t, savedPoker)
	if _, err := p.Move(ann, message.Message{"type": message.TypePokerFold}); err != nil {
		t.Fatal(err)
	}
	for _, viewer := range []string{ann, bob, ""} {
		view := p.View(viewer, pokerTable()).(*message.PokerState)
		if len(view.LastHands) != 1 || view.LastHands[0].WinnerID != bob || view.LastHands[0].Pot != 200 || len(view.LastHands[0].Hands) != 0 {
			t.Errorf("viewer %q gets %+v", viewer, view.LastHands)
		}
	}
	if saved := save(t, p); strings.Contains(saved, `"hands"`) {
		t.Errorf("the folded hand is kept: %s", saved)
	}
}

func TestPokerMovesAndTimeout(t *testing.T) {
	move := func(player, data string, command message.Message) pokerPosition {
		t.Helper()
		p := decodePoker(t, data)
		if effect, err := p.Move(player, command); err != nil || effect != (Effect{Played: true, RestartTurn: true}) {
			t.Errorf("%v: %+v, %v", command, effect, err)
		}
		return p
	}
	p := move(ann, savedPoker, message.Message{"type": message.TypePokerRaise, "amount": 300.0})
	if p.CurrentPlayer() != bob || p.st.Players[0].Bet != 300 || p.HasNews() {
		t.Errorf("after a raise: %+v", p.st)
	}
	p = move(ann, savedPoker, message.Message{"type": message.TypePokerCall})
	if p.CurrentPlayer() != bob || p.st.Pot != 400 || len(p.st.Board) != 4 {
		t.Errorf("after a call: %+v", p.st)
	}
	checked := save(t, p)
	p = move(bob, checked, message.Message{"type": message.TypePokerCheck})
	p = move(ann, save(t, p), message.Message{"type": message.TypePokerCheck})
	p = move(bob, save(t, p), message.Message{"type": message.TypePokerCheck})
	p = move(ann, save(t, p), message.Message{"type": message.TypePokerCheck})
	if !p.HasNews() || len(p.st.LastHands) != 1 || len(p.st.LastHands[0].Hands) != 2 {
		t.Errorf("after a showdown: %+v", p.st)
	}

	p = decodePoker(t, savedPoker)
	if effect, missed, err := p.Timeout(); err != nil || missed.Action != message.MissedActionFold || effect.Played || !effect.RestartTurn {
		t.Errorf("with a bet: %+v, %+v, %v", effect, missed, err)
	}
	if p.HasNews() || p.st.Number != 8 {
		t.Errorf("after a fold: %+v", p.st)
	}
	p = decodePoker(t, checked)
	if _, missed, err := p.Timeout(); err != nil || missed.Action != message.MissedActionCheck || p.CurrentPlayer() != ann {
		t.Errorf("without a bet: %+v, %v", missed, err)
	}
}

func TestWrongPokerPositions(t *testing.T) {
	if again := save(t, decodePoker(t, savedPoker)); again != savedPoker {
		t.Errorf("saved as %s\nwant     %s", again, savedPoker)
	}
	for name, change := range map[string][2]string{
		"json": {`{"players"`, `{players`}, "dealer": {`"dealer_id":"ann","number":7`, `"dealer_id":"eve","number":7`}, "number": {`"number":7`, `"number":0`},
		"mover": {`"to_move":"ann"`, `"to_move":"eve"`}, "nobody moves": {`"to_move":"ann",`, ``}, "stack": {`"stack":1400`, `"stack":-1`},
		"hand": {`["AH","KD"]`, `["AH"]`}, "card": {`"KD"`, `"1D"`}, "same card": {`"KD"`, `"QS"`}, "deck": {`["9H","9D"]`, `["9H"]`},
		"last board": {`"5C"`, `"C"`}, "last hand": {`"4S"`, `"S"`}, "owner of the last hand": {`"hands":{"ann"`, `"hands":{"eve"`},
	} {
		data := strings.Replace(savedPoker, change[0], change[1], 1)
		if data == savedPoker {
			t.Fatalf("%s: nothing is changed", name)
		}
		if _, err := All().Decode(Poker, []byte(data)); err == nil {
			t.Errorf("%s: the position is accepted", name)
		}
	}
}

func TestPokerBotChoice(t *testing.T) {
	state := func(pot, mine, theirs, stack int) *message.PokerState {
		toCall := theirs - mine
		return &message.PokerState{Pot: pot, Bets: map[string]int{ann: mine, bob: theirs}, BigBlind: 20, ToCall: toCall, RaiseMin: theirs + max(20, toCall), RaiseMax: mine + stack}
	}
	free, bet, allIn := state(100, 0, 0, 1000), state(100, 0, 100, 1000), state(100, 0, 1000, 1000)
	allIn.RaiseMin, allIn.RaiseMax = 0, 0
	short := state(0, 10, 20, 100)
	raise := func(amount int) message.Message {
		return message.Message{"type": message.TypePokerRaise, "amount": amount}
	}
	fold, check, call := message.Message{"type": message.TypePokerFold}, message.Message{"type": message.TypePokerCheck}, message.Message{"type": message.TypePokerCall}
	for _, tt := range []struct {
		name   string
		state  *message.PokerState
		equity float64
		bluff  bool
		size   float64
		want   message.Message
	}{
		{"checks a weak hand", free, 0.4, false, 0, check},
		{"bets a half of the pot", free, 0.65, false, 0, raise(50)},
		{"bets the pot", free, 0.65, false, 1, raise(100)},
		{"bluffs", free, 0.2, true, 0, raise(50)},
		{"folds a weak hand", bet, 0.3, false, 0, fold},
		{"does not bluff with a raise", bet, 0.3, true, 0, fold},
		{"calls", bet, 0.6, false, 0, call},
		{"raises a strong hand", bet, 0.9, false, 0, raise(250)},
		{"calls all in", allIn, 0.7, false, 0, call},
		{"does not call all in with a pair of nothing", allIn, 0.5, false, 0, fold},
		{"puts in everything with few chips", short, 0.6, false, 0, raise(110)},
		{"but not with a weak hand", short, 0.2, false, 0, fold},
	} {
		if got := pokerBotMove(tt.state, tt.equity, tt.bluff, tt.size); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	if _, err := All().BotMove(Poker, &message.PokerState{}); err == nil {
		t.Error("the bot moves without cards")
	}
}

// The bot wins against those who do not look at their cards, and all its moves are allowed.
func TestPokerBotWins(t *testing.T) {
	const games = 40
	for name, move := range map[string]func(view *message.PokerState) message.Message{
		"always calls": func(view *message.PokerState) message.Message {
			if view.ToCall > 0 {
				return message.Message{"type": message.TypePokerCall}
			}
			return message.Message{"type": message.TypePokerCheck}
		},
		"moves at random": func(view *message.PokerState) message.Message {
			switch n := rand.IntN(4); {
			case n == 0 && view.RaiseMax > 0:
				return message.Message{"type": message.TypePokerRaise, "amount": view.RaiseMin + rand.IntN(view.RaiseMax-view.RaiseMin+1)}
			case view.ToCall == 0:
				return message.Message{"type": message.TypePokerCheck}
			case n == 1:
				return message.Message{"type": message.TypePokerFold}
			default:
				return message.Message{"type": message.TypePokerCall}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			won, hands := 0, 0
			for range games {
				p, err := All().New(Poker, []string{ann, bob})
				if err != nil {
					t.Fatal(err)
				}
				for {
					if loser, _, over := p.Result(); over {
						if loser == ann {
							won++
						}
						hands += p.(pokerPosition).st.Number
						break
					}
					player := p.CurrentPlayer()
					var command message.Message
					if player == bob {
						command = botMove(t, p, player, Poker)
					} else {
						command = move(p.View(player, pokerTable()).(*message.PokerState))
					}
					if _, err := p.Move(player, command); err != nil {
						t.Fatalf("%v: %v", command, err)
					}
				}
			}
			t.Logf("%d of %d games, %d hands in a game", won, games, hands/games)
			if won <= games/2 {
				t.Errorf("the bot has won only %d of %d games", won, games)
			}
		})
	}
}
