package games

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/game/twentyone"
	"github.com/Mupk0/cardGames/internal/message"
)

// savedTwentyOne is the second deal; bob deals and ann moves.
const savedTwentyOne = `{"players":[{"id":"ann","hand":["6S","9D"],"won":1},{"id":"bob","hand":["7S","KC"],"won":0}],"dealer_id":"bob","deal":2,` +
	`"deck":["AS","JH"],"last_deal":{"dealer_id":"ann","winner_id":"ann","hands":{"ann":["AC","AH"],"bob":["6C","KD"]}}}`

func decodeTwentyOne(t *testing.T, data string) twentyOnePosition {
	t.Helper()
	p, err := All().Decode(TwentyOne, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return p.(twentyOnePosition)
}

func twentyOneTable(p Position) Table {
	return Table{GameID: "g", Players: []message.Player{{ID: ann}, {ID: bob}}, CurrentPlayer: p.CurrentPlayer(), TurnTimeout: 30, MaxMissedTurns: 3}
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The whole message, so that a change of the code cannot change it unnoticed.
func TestTwentyOneState(t *testing.T) {
	p := decodeTwentyOne(t, savedTwentyOne)
	const want = `{"type":"twenty_one_state","game_id":"g","players":[{"id":"ann","username":"","hand_size":2},{"id":"bob","username":"","hand_size":2}],` +
		`"current_player":"ann","finished":false,"winner":"","elapsed_time":0,"turn_elapsed_time":0,"turn_timeout":30,"missed_turns":0,"max_missed_turns":3,` +
		`"hand":["7S","KC"],"points":11,"dealer_id":"bob","deal":2,"stopped":[],"won":{"ann":1,"bob":0},"deals_to_win":5,` +
		`"last_deal":{"dealer_id":"ann","winner_id":"ann","hands":[{"player_id":"ann","cards":["AC","AH"],"points":22},{"player_id":"bob","cards":["6C","KD"],"points":10}]}}`
	if got := jsonOf(t, p.View(bob, twentyOneTable(p))); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// Until a deal is finished, a message must not depend on anything that its receiver may not know. Otherwise it
// would tell them something about it. The same is true for the moves of the bot.
func TestTwentyOneHidesSecrets(t *testing.T) {
	for range 100 {
		p, err := All().New(TwentyOne, []string{ann, bob})
		if err != nil {
			t.Fatal(err)
		}
		for player := p.CurrentPlayer(); player != ""; player = p.CurrentPlayer() {
			for i, viewer := range []string{ann, bob, ""} {
				other := decodeTwentyOne(t, jsonOf(t, p))
				// The others get other cards, and the deck another order
				var hidden []string
				for j, q := range other.st.Players {
					if j != i {
						hidden = append(hidden, q.Hand...)
					}
				}
				hidden = append(hidden, other.st.Deck...)
				slices.Reverse(hidden)
				for j := range other.st.Players {
					if n := len(other.st.Players[j].Hand); j != i {
						other.st.Players[j].Hand, hidden = hidden[:n:n], hidden[n:]
					}
				}
				other.st.Deck = hidden
				if got, want := jsonOf(t, other.View(viewer, twentyOneTable(p))), jsonOf(t, p.View(viewer, twentyOneTable(p))); got != want {
					t.Fatalf("viewer %q can see a difference:\n%s\n%s", viewer, got, want)
				}
			}
			move(t, p, player)
		}
	}
}

func move(t *testing.T, p Position, player string) Effect {
	t.Helper()
	command, err := All().BotMove(TwentyOne, p.View(player, twentyOneTable(p)))
	if err != nil {
		t.Fatal(err)
	}
	effect, err := p.Move(player, command)
	if err != nil {
		t.Fatalf("%v: %v", command, err)
	}
	return effect
}

func TestTwentyOneBot(t *testing.T) {
	for _, tt := range []struct {
		hand   []string
		dealer bool
		want   string
	}{
		{[]string{"6S", "9S"}, false, message.TypeTakeCard},
		{[]string{"6S", "10S"}, false, message.TypeStand},
		{[]string{"6S", "10S"}, true, message.TypeTakeCard},
		{[]string{"7S", "10S"}, true, message.TypeStand},
		{[]string{"AS", "AC"}, true, message.TypeStand},
	} {
		st := &twentyone.State{Players: []twentyone.Player{{ID: ann, Hand: tt.hand}, {ID: bob, Hand: []string{"6D", "6H"}}}, DealerID: bob, Number: 1}
		if tt.dealer {
			st.DealerID, st.DealersTurn = ann, true
		}
		p := twentyOnePosition{st}
		got, err := All().BotMove(TwentyOne, p.View(ann, twentyOneTable(p)))
		if err != nil || got.Type() != tt.want {
			t.Errorf("%v, dealer %t: %v, %v, want %s", tt.hand, tt.dealer, got, err, tt.want)
		}
	}
	if _, err := All().BotMove(TwentyOne, &message.GameState{}); err == nil {
		t.Error("the bot reads the state of another game")
	}
}

func TestTwentyOneTurns(t *testing.T) {
	p := decodeTwentyOne(t, savedTwentyOne)
	if !p.HasNews() {
		t.Error("the end of the last deal is not news")
	}
	turn := Effect{Played: true, RestartTurn: true}
	if view := p.View("", twentyOneTable(p)).(*message.TwentyOneState); len(view.Stopped) != 0 {
		t.Errorf("stopped = %v", view.Stopped)
	}
	if got, err := p.Move(ann, message.Message{"type": message.TypeTakeCard}); err != nil || got != turn { // 26: the deal is over
		t.Fatalf("effect = %+v, %v", got, err)
	}
	if !p.HasNews() || p.st.Number != 3 || p.st.LastDeal.WinnerID != bob {
		t.Errorf("state = %+v", p.st)
	}

	p = decodeTwentyOne(t, savedTwentyOne)
	effect, missed, err := p.Timeout()
	if err != nil || effect != (Effect{RestartTurn: true}) || missed.Action != message.MissedActionStand || missed.Cards == nil {
		t.Errorf("timeout: %+v, %+v, %v", effect, missed, err)
	}
	if p.HasNews() || p.CurrentPlayer() != bob {
		t.Errorf("after the timeout: news %t, next is %s", p.HasNews(), p.CurrentPlayer())
	}
	for _, viewer := range []string{ann, bob, ""} {
		if view := p.View(viewer, twentyOneTable(p)).(*message.TwentyOneState); !slices.Equal(view.Stopped, []string{ann}) {
			t.Errorf("%q sees that %v have stopped", viewer, view.Stopped)
		}
	}

	p.st.Players[1].Won = twentyone.DealsToWin
	if loser, reason, over := p.Result(); loser != ann || reason != message.FinishReasonDeals || !over {
		t.Errorf("result = %s, %s, %t", loser, reason, over)
	}
}

func TestWrongTwentyOnePositions(t *testing.T) {
	for name, change := range map[string][2]string{
		"json": {`{"players"`, `{players`}, "one player": {`,{"id":"bob","hand":["7S","KC"],"won":0}`, ``},
		"dealer": {`"dealer_id":"bob"`, `"dealer_id":"eve"`}, "hand": {`"KC"`, `"99X"`}, "deck": {`"JH"`, `"J"`},
		"last deal": {`"KD"`, `"KX"`},
	} {
		data := strings.Replace(savedTwentyOne, change[0], change[1], 1)
		if data == savedTwentyOne {
			t.Fatalf("%s: nothing is changed", name)
		}
		if _, err := All().Decode(TwentyOne, []byte(data)); err == nil {
			t.Errorf("%s: the position is accepted", name)
		}
	}
	if p := decodeTwentyOne(t, savedTwentyOne); !reflect.DeepEqual(jsonOf(t, p), savedTwentyOne) {
		t.Errorf("saved as %s", jsonOf(t, p))
	}
}
