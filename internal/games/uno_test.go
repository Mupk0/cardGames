package games

import (
	"slices"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/game/uno"
	"github.com/Mupk0/cardGames/internal/message"
)

// unoGame is a game with these hands, a red five on the table and ann to move. All the other cards are in the deck,
// first those named here.
func unoGame(t *testing.T, anns, bobs, deck string) unoPosition {
	t.Helper()
	st := &uno.State{
		Players:  []uno.Player{{ID: ann, Hand: strings.Fields(anns)}, {ID: bob, Hand: strings.Fields(bobs)}},
		PlayerID: ann, Deck: strings.Fields(deck), Played: []string{"R5a"}, Color: "R",
	}
	used := slices.Concat(st.Players[0].Hand, st.Players[1].Hand, st.Deck, st.Played)
	for _, card := range uno.NewDeck() {
		if !slices.Contains(used, card) {
			st.Deck = append(st.Deck, card)
		}
	}
	return decodeUno(t, jsonOf(t, st))
}

func decodeUno(t *testing.T, data string) unoPosition {
	t.Helper()
	p, err := All().Decode(Uno, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return p.(unoPosition)
}

// The whole message, so that a change of the code cannot change it unnoticed.
func TestUnoState(t *testing.T) {
	p := unoGame(t, "G1a", "B1a Wa", "R2a")
	if _, err := p.Move(ann, message.Message{"type": message.TypeUnoDraw}); err != nil {
		t.Fatal(err)
	}
	table := twentyOneTable(p)
	const common = `"game_id":"g","players":[{"id":"ann","username":"","hand_size":2},{"id":"bob","username":"","hand_size":2}],` +
		`"current_player":"ann","finished":false,"winner":"","elapsed_time":0,"turn_elapsed_time":0,"turn_timeout":30,"missed_turns":0,"max_missed_turns":3,`
	for viewer, want := range map[string]string{
		ann: `{"type":"uno_state",` + common + `"hand":["G1a","R2a"],"top_card":"R5a","color":"R","drawn_card":"R2a","deck_size":103}`,
		bob: `{"type":"uno_state",` + common + `"hand":["B1a","Wa"],"top_card":"R5a","color":"R","deck_size":103}`,
		"":  `{"type":"uno_watch_state",` + common + `"hand":[],"top_card":"R5a","color":"R","deck_size":103}`,
	} {
		if got := jsonOf(t, p.View(viewer, table)); got != want {
			t.Errorf("%q got %s\nwant %s", viewer, got, want)
		}
	}
}

// Databases contain games in this form, so it must stay readable.
func TestSavedUnoFormat(t *testing.T) {
	p := unoGame(t, "G1a R2a", "B1a", "")
	p.st.Drawn, p.st.Stuck, p.st.Deck = "R2a", 1, []string{"Y1a"}
	const want = `{"players":[{"id":"ann","hand":["G1a","R2a"]},{"id":"bob","hand":["B1a"]}],"player_id":"ann","deck":["Y1a"],` +
		`"played":["R5a"],"color":"R","drawn":"R2a","stuck":1}`
	if got := jsonOf(t, p); got != want {
		t.Errorf("saved as %s\nwant     %s", got, want)
	}
}

// A message must not depend on anything that its receiver may not know, and neither may the moves of the bot.
func TestUnoHidesSecrets(t *testing.T) {
	for range 50 {
		p, err := All().New(Uno, []string{ann, bob})
		if err != nil {
			t.Fatal(err)
		}
		for moves := 0; p.CurrentPlayer() != ""; moves++ {
			if moves > 5000 {
				t.Fatal("two bots cannot end the game")
			}
			player := p.CurrentPlayer()
			for i, viewer := range []string{ann, bob, ""} {
				other := decodeUno(t, jsonOf(t, p))
				var hidden []string // the others get other cards, and the deck another order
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
				if viewer != player {
					other.st.Drawn = "" // nor may they know that the drawn card fits
				}
				if got, want := jsonOf(t, other.View(viewer, twentyOneTable(p))), jsonOf(t, p.View(viewer, twentyOneTable(p))); got != want {
					t.Fatalf("viewer %q can see a difference:\n%s\n%s", viewer, got, want)
				}
			}
			command, err := All().BotMove(Uno, p.View(player, twentyOneTable(p)))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.Move(player, command); err != nil {
				t.Fatalf("%v: %v", command, err)
			}
		}
	}
}

func TestUnoBot(t *testing.T) {
	for _, tt := range []struct {
		name, hand, opponent, drawn, want string
	}{
		{"nothing fits", "G1a B2a", "Y1a Y2a Y3a", "", "uno_draw"},
		{"cards that keep the turn first", "R1a RSa Wa", "Y1a Y2a Y3a", "", "RSa"},
		{"a draw two before a skip", "RSa RDa", "Y1a Y2a Y3a", "", "RDa"},
		{"the color that it has more of", "R1a G5a G1a G2a", "Y1a Y2a Y3a", "", "G5a"},
		{"saves the black cards", "Wa R1a", "Y1a Y2a Y3a", "", "R1a"},
		{"a wild card and its best color", "Wa B1a B2a G1a", "Y1a Y2a Y3a", "", "Wa B"},
		{"a draw four last", "Wa Fa B1a", "Y1a Y2a Y3a", "", "Wa B"},
		{"a draw four in a hurry", "Wa Fa B1a", "Y1a Y2a", "", "Fa B"},
		{"no draw four with the color", "Fa R1a", "Y1a", "", "R1a"},
		{"only the drawn card", "R1a R2a", "Y1a", "R2a", "R2a"},
		{"no color left", "Wa", "Y1a", "", "Wa R"},
	} {
		p := unoGame(t, tt.hand, tt.opponent, "")
		p.st.Drawn = tt.drawn
		got, err := All().BotMove(Uno, p.View(ann, twentyOneTable(p)))
		if err != nil {
			t.Fatal(err)
		}
		if text := strings.TrimSpace(got.String("card") + " " + got.String("color")); text != tt.want && got.Type() != tt.want {
			t.Errorf("%s: %v, want %s", tt.name, got, tt.want)
		}
		if _, err := p.Move(ann, got); err != nil {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	if _, err := All().BotMove(Uno, &message.GameState{}); err == nil {
		t.Error("the bot reads the state of another game")
	}
	// A drawn card that does not fit ends the turn by itself, but an old position may have it
	pass, err := All().BotMove(Uno, &message.UnoState{Hand: []string{"G1a"}, TopCard: "R5a", Color: "R", DrawnCard: "G1a"})
	if err != nil || pass.Type() != message.TypeUnoPass {
		t.Errorf("%v, %v", pass, err)
	}
}

func TestUnoTimeout(t *testing.T) {
	for _, tt := range []struct {
		name, deck string
		drawn      bool
		action     string
		cards      []string
		hand       int
	}{
		{"a card that fits is not played", "R2a", false, message.MissedActionDraw, []string{"R2a"}, 2},
		{"a card that does not fit", "B2a", false, message.MissedActionDraw, []string{"B2a"}, 2},
		{"drawn before", "R2a", true, message.MissedActionPass, []string{}, 2},
	} {
		p := unoGame(t, "G1a", "B1a", tt.deck)
		if tt.drawn {
			if effect, err := p.Move(ann, message.Message{"type": message.TypeUnoDraw}); err != nil || effect != (Effect{Played: true, RestartTurn: true}) {
				t.Fatalf("%+v, %v", effect, err)
			}
		}
		effect, missed, err := p.Timeout()
		if err != nil || effect != (Effect{RestartTurn: true}) || missed.Action != tt.action || !slices.Equal(missed.Cards, tt.cards) || missed.Cards == nil {
			t.Errorf("%s: %+v, %+v, %v", tt.name, effect, missed, err)
		}
		if p.CurrentPlayer() != bob || len(p.hand(ann)) != tt.hand {
			t.Errorf("%s: %+v", tt.name, p.st)
		}
	}
	p := unoGame(t, "G1a", "B1a", "")
	p.st.Deck = nil
	if _, missed, err := p.Timeout(); err != nil || missed.Action != message.MissedActionPass || p.CurrentPlayer() != bob {
		t.Errorf("nothing to draw: %+v, %v", missed, err)
	}
}

func TestUnoResult(t *testing.T) {
	p := unoGame(t, "R1a", "B1a", "")
	if _, err := p.Move(ann, message.Message{"type": message.TypeUnoPlay, "card": "R1a"}); err != nil {
		t.Fatal(err)
	}
	if loser, reason, over := p.Result(); loser != bob || reason != message.FinishReasonCards || !over || p.CurrentPlayer() != "" {
		t.Errorf("result = %s, %s, %t", loser, reason, over)
	}
	decodeUno(t, jsonOf(t, p)) // the last position is loaded too
}

func TestWrongUnoPositions(t *testing.T) {
	good := jsonOf(t, unoGame(t, "G1a", "B1a", "R2a"))
	for name, change := range map[string][2]string{
		"json": {`{"players"`, `{players`}, "one player": {`,{"id":"bob","hand":["B1a"]}`, ``},
		"mover": {`"player_id":"ann"`, `"player_id":"eve"`}, "no card": {`"played":["R5a"]`, `"played":[]`},
		"color": {`"color":"R"`, `"color":""`}, "drawn": {`"color":"R"`, `"color":"R","drawn":"B1a"`},
		"unknown card": {`"R2a"`, `"7S"`}, "twice": {`"R2a"`, `"G1a"`}, "lost": {`"R2a",`, ``},
	} {
		data := strings.Replace(good, change[0], change[1], 1)
		if data == good {
			t.Fatalf("%s: nothing is changed", name)
		}
		if _, err := All().Decode(Uno, []byte(data)); err == nil {
			t.Errorf("%s: the position is accepted", name)
		}
	}
}
