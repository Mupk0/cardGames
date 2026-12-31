package games

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/message"
)

const ann, bob = "ann", "bob"

func decode(t *testing.T, data string) Position {
	t.Helper()
	p, err := All().Decode(Durak, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func viewOf(p Position, viewer string, table Table) *message.GameState {
	return p.View(viewer, table).(*message.GameState)
}

// Every game must start, survive saving, and move on when the player to move does nothing.
func TestEveryEngine(t *testing.T) {
	for kind := range All() {
		p, err := All().New(kind, []string{ann, bob})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if _, _, over := p.Result(); over || !slices.Contains([]string{ann, bob}, p.CurrentPlayer()) {
			t.Errorf("%s: over=%v, current player %q", kind, over, p.CurrentPlayer())
		}
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		restored, err := All().Decode(kind, data)
		if err != nil || !reflect.DeepEqual(p.View(ann, Table{}), restored.View(ann, Table{})) {
			t.Errorf("%s: a saved game differs: %v", kind, err)
		}

		if effect, _, err := p.Timeout(); err != nil || effect.Played || !effect.RestartTurn {
			t.Errorf("%s: timeout: %+v, %v", kind, effect, err)
		}

		if _, err := All().New(kind, []string{ann}); err == nil {
			t.Errorf("%s: started with one player", kind)
		}
		if _, err := All().Decode(kind, []byte(`{}`)); err == nil {
			t.Errorf("%s: an empty position is accepted", kind)
		}
	}
	if _, err := All().New("chess", []string{ann, bob}); err == nil {
		t.Error("an unknown game was started")
	}
	if _, err := All().Decode("chess", []byte(`{}`)); err == nil {
		t.Error("an unknown game was decoded")
	}
}

// savedDurak is the stored form of a game: databases contain it, so it must stay readable.
const savedDurak = `{"players":[{"id":"ann","hand":["6S","9D"]},{"id":"bob","hand":["7S","KC"]}],"attacker_id":"ann","defender_id":"bob",` +
	`"phase":"attack","round":3,"trump_card":"2H","deck":["AS","2H"],"pending_attacks":["6S"],"table_cards":{"6C":"8C"},"table_order":["6C"],` +
	`"discarded_cards":["JC"],"last_attack":"6C","last_defence":"8C"}`

// The same with cards chosen for the defence and the table of a round that ended at once.
var savedDefence = strings.NewReplacer(`"attack","round"`, `"defend","round"`, `"pending_attacks":["6S"],`, ``, `{"6C":"8C"}`, `{"6C":""}`,
	`"discarded_cards":["JC"],`, `"discarded_cards":["JC"],"pending_defence":{"6C":"KC"},`,
	`"last_defence":"8C"`, `"last_defence":"8C","last_table":{"9S":"10S"}`).Replace(savedDurak)

func TestSavedDurakFormat(t *testing.T) {
	for _, saved := range []string{savedDurak, savedDefence} {
		data, err := json.Marshal(decode(t, saved))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != saved {
			t.Errorf("saved as %s\nwant     %s", data, saved)
		}
	}
	for _, change := range [][2]string{{`"6C":"KC"`, `"6C":"K"`}, {`"9S":"10S"`, `"S":"10S"`}} {
		if _, err := All().Decode(Durak, []byte(strings.Replace(savedDefence, change[0], change[1], 1))); err == nil {
			t.Errorf("%s is accepted", change[1])
		}
	}
}

func TestWrongDurakPositions(t *testing.T) {
	for name, change := range map[string][2]string{
		"json": {`{"players"`, `{players`}, "one player": {`,{"id":"bob","hand":["7S","KC"]}`, ``},
		"attacker": {`"attacker_id":"ann"`, `"attacker_id":"eve"`}, "defender": {`"defender_id":"bob"`, `"defender_id":""`},
		"phase": {`"attack","round"`, `"rest","round"`}, "trump": {`"2H","deck"`, `"","deck"`},
		"hand": {`"KC"`, `"99X"`}, "deck": {`"AS"`, `"XS"`}, "selected": {`["6S"]`, `["6"]`},
		"attack card": {`{"6C":"8C"}`, `{"C":""}`}, "defence": {`{"6C":"8C"}`, `{"6C":"C"}`}, "order": {`["6C"]`, `["C"]`}, "discarded": {`"JC"`, `"1C"`},
		"last pair": {`"last_defence":"8C"`, `"last_defence":"8"`},
	} {
		data := strings.Replace(savedDurak, change[0], change[1], 1)
		if data == savedDurak {
			t.Fatalf("%s: nothing is changed", name)
		}
		if _, err := All().Decode(Durak, []byte(data)); err == nil {
			t.Errorf("%s: the position is accepted", name)
		}
	}
}

// Nobody learns the cards of others, which cards are selected, and that the defender has nothing to beat with.
func TestDurakHidesSecrets(t *testing.T) {
	attack := decode(t, savedDurak)
	pickup := decode(t, strings.Replace(savedDurak, `"attack","round"`, `"pickup","round"`, 1))
	table := Table{Players: []message.Player{{ID: ann}, {ID: bob}}}
	for _, tt := range []struct {
		viewer, secrets, phase string
		selected               int
	}{
		{ann, "7S KC AS JC", "defend", 1},
		{bob, "6S 9D AS JC", "pickup", 0},
		{"", "6S 9D 7S KC AS JC", "defend", 0},
	} {
		view := viewOf(attack, tt.viewer, table)
		data, err := json.Marshal(view)
		if err != nil {
			t.Fatal(err)
		}
		for _, card := range strings.Fields(tt.secrets) {
			if strings.Contains(string(data), `"`+card+`"`) {
				t.Errorf("viewer %q sees %s: %s", tt.viewer, card, data)
			}
		}
		if len(view.PendingAttacks) != tt.selected || view.PendingAttacksCount != 1 || view.Players[0].HandSize != 2 || view.Players[1].HandSize != 2 {
			t.Errorf("viewer %q: %+v", tt.viewer, view)
		}
		if got := viewOf(pickup, tt.viewer, table).Phase; got != tt.phase {
			t.Errorf("viewer %q: phase %s, want %s", tt.viewer, got, tt.phase)
		}
	}
	if table.Players[0].HandSize != 0 {
		t.Error("the table of the caller was changed")
	}
}

// Nobody but the defender learns which cards are chosen for the defence, nor that there are any.
func TestDurakHidesDefence(t *testing.T) {
	p := decode(t, savedDefence)
	table := Table{Players: []message.Player{{ID: ann}, {ID: bob}}}
	if view := viewOf(p, bob, table); view.PendingDefence["6C"] != "KC" || view.TableCards["6C"] != "" || view.LastTable != nil {
		t.Errorf("the defender sees %+v", view)
	}
	for _, viewer := range []string{ann, ""} {
		if view := viewOf(p, viewer, table); len(view.PendingDefence) != 0 || view.TableCards["6C"] != "" || view.Players[1].HandSize != 2 {
			t.Errorf("viewer %q sees %+v", viewer, view)
		}
	}
	for _, tt := range []struct {
		command message.Move
		want    Effect
	}{
		{message.UnselectCard{Card: "KC"}, Effect{Private: true}},
		{message.SelectDefence{Card: "KC", AttackCard: "6C"}, Effect{Private: true}},
		{message.EndTurn{}, Effect{Played: true, RestartTurn: true}},
	} {
		if got, err := p.Move(bob, tt.command); err != nil || got != tt.want {
			t.Errorf("%v: %+v, %v, want %+v", tt.command, got, err, tt.want)
		}
	}

	p = decode(t, savedDefence)
	if _, missed, err := p.Timeout(); err != nil || missed.Action != message.MissedActionDefend || !slices.Equal(missed.Cards, []string{"KC"}) {
		t.Errorf("timeout: %+v, %v", missed, err)
	}
}

func TestFinishedDurak(t *testing.T) {
	view := viewOf(decode(t, savedDurak), ann, Table{Finished: true, LoserID: bob, FinishReason: message.FinishReasonGiveUp})
	if view.Phase != "finished" || !view.Finished || view.Winner != bob || view.AttackerID != "" || view.DefenderID != "" ||
		len(view.TableCards) != 0 || view.PendingAttacksCount != 0 || len(view.PendingAttacks) != 0 {
		t.Errorf("view = %+v", view)
	}
	if len(view.Hand) != 2 || view.LastDefendedPair == nil || view.LastDefendedPair.DefendCard != "8C" {
		t.Errorf("the last position is not shown: %+v", view)
	}
}

func TestDurakTurns(t *testing.T) {
	p := decode(t, strings.Replace(savedDurak, `["6S"]`, `[]`, 1))
	for _, tt := range []struct {
		player  string
		command message.Move
		want    Effect
	}{
		{ann, message.PlayCard{Card: "6S"}, Effect{}}, // only selected
		{ann, message.UnselectCard{Card: "6S"}, Effect{}},
		{ann, message.PlayCard{Card: "6S"}, Effect{}},
		{ann, message.EndTurn{}, Effect{Played: true, RestartTurn: true}},
		{bob, message.Pickup{}, Effect{Played: true, RestartTurn: true}},
	} {
		if got, err := p.Move(tt.player, tt.command); err != nil || got != tt.want {
			t.Errorf("%v: %+v, %v, want %+v", tt.command, got, err, tt.want)
		}
	}
	if _, err := p.Move(ann, message.PlayCard{}); err == nil {
		t.Error("a move without a card is accepted")
	}
}

// Every move of the schema belongs to one of the games, which knows it, and the others refuse it.
func TestEveryMoveHasItsGame(t *testing.T) {
	moves := []message.Move{
		message.PlayCard{}, message.SelectDefence{}, message.UnselectCard{}, message.EndTurn{}, message.Pickup{},
		message.TakeCard{}, message.Stand{},
		message.UnoPlay{}, message.UnoDraw{}, message.UnoPass{},
		message.PokerFold{}, message.PokerCheck{}, message.PokerCall{}, message.PokerRaise{},
	}
	raw, err := os.ReadFile("../../schema/websocket.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct{ Client []struct{ Name, Game string } }
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, m := range schema.Client {
		if m.Game != "" && !slices.ContainsFunc(moves, func(move message.Move) bool { return move.Type() == m.Name }) {
			t.Errorf("add %s to this test", m.Name)
		}
	}
	for _, move := range moves {
		if _, err := All().Known(move.Game()); err != nil {
			t.Errorf("%s: unknown game %q", move.Type(), move.Game())
		}
		for kind := range All() {
			p, err := All().New(kind, []string{ann, bob})
			if err != nil {
				t.Fatal(err)
			}
			_, err = p.Move(p.CurrentPlayer(), move)
			var appErr *apperr.Error
			if wrong := errors.As(err, &appErr) && appErr.Code == apperr.WrongGame; wrong != (kind != move.Game()) {
				t.Errorf("%s in %s: %v", move.Type(), kind, err)
			}
		}
	}
}
