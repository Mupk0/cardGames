package message

import (
	"encoding/json"
	"maps"
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestValidate_nil(t *testing.T) {
	if err := Validate(nil); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateMessageType_missing(t *testing.T) {
	if err := validateType(Message{}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateSetReadyMessage(t *testing.T) {
	if err := validateSetReady(Message{"ready": true}); err != nil {
		t.Fatal(err)
	}
	if err := validateSetReady(Message{"ready": "true"}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []Message{{}, {"ready": "maybe"}, {"ready": 1.0}} {
		if err := validateSetReady(m); err == nil {
			t.Errorf("%v is accepted", m)
		}
	}
}

func TestValidateKind(t *testing.T) {
	for _, base := range []Message{{"type": "set_ready", "ready": true}, {"type": "create_invite"}, {"type": "accept_bot"}} {
		for kind, ok := range map[any]bool{"durak": true, "": false, 5.0: false, true: false} {
			if err := Validate(base); err != nil {
				t.Errorf("%v: %v", base, err)
			}
			m := maps.Clone(base)
			m["kind"] = kind
			if err := Validate(m); (err == nil) != ok {
				t.Errorf("%v: %v", m, err)
			}
		}
	}
}

func TestValidateAcceptInvite(t *testing.T) {
	for _, m := range []Message{{"code": "ABC"}, {"code": "ABC", "host": true}, {}, {"code": ""}, {"code": 5.0}, {"code": strings.Repeat("A", 65)}} {
		m["type"] = "accept_invite"
		if err, want := Validate(m), len(m) == 2 && m["code"] == "ABC"; (err == nil) != want {
			t.Errorf("%v: %v", m, err)
		}
	}
}

func TestValidatePlayCardMessage(t *testing.T) {
	if err := validatePlayCard(Message{
		"card": "AS",
	}); err != nil {
		t.Fatal(err)
	}
	if err := validatePlayCard(Message{
		"card":       "AS",
		"card_index": float64(3),
	}); err != nil {
		t.Fatal(err)
	}
	if err := validatePlayCard(Message{
		"card": "XX",
	}); err == nil {
		t.Fatal("want error")
	}
	for field, values := range map[string]map[any]bool{
		"card_index": {
			0.0: true, float64(MaxCardIndex): true, "3": true,
			-1.0: false, float64(MaxCardIndex + 1): false, 1.5: false, "-1": false, strconv.Itoa(MaxCardIndex + 1): false, "x": false, true: false,
		},
		"defending_card": {"KD": true, "": false, "XX": false, 5.0: false},
		"attack_card":    {"KD": true, "": false, "XX": false, 5.0: false},
	} {
		for value, ok := range values {
			m := Message{"type": "play_card", "card": "AS", field: value}
			if err := Validate(m); (err == nil) != ok {
				t.Errorf("%v: %v", m, err)
			}
		}
	}
}

func TestValidateGetGameStateMessage(t *testing.T) {
	if err := validateGetGameState(Message{"game_id": "ab"}); err != nil {
		t.Fatal(err)
	}
	if err := validateGetGameState(Message{"game_id": "bad id"}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateWatchGame(t *testing.T) {
	for _, m := range []Message{{"game_id": "ab"}, {}, {"game_id": ""}, {"game_id": "bad id"}, {"game_id": 5.0}} {
		m["type"] = "watch_game"
		if err, want := Validate(m), m["game_id"] == "ab"; (err == nil) != want {
			t.Errorf("%v: %v", m, err)
		}
	}
}

func TestValidate_typeOnly(t *testing.T) {
	if err := Validate(Message{"type": "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if err := Validate(Message{"type": "end_turn", "x": 1}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateUnselectCardMessage(t *testing.T) {
	if err := Validate(Message{"type": "unselect_card", "card": "10H"}); err != nil {
		t.Fatal(err)
	}
	for _, msg := range []Message{
		{"type": "unselect_card"},
		{"type": "unselect_card", "card": ""},
		{"type": "unselect_card", "card": "XX"},
		{"type": "unselect_card", "card": nil},
		{"type": "unselect_card", "card": "10H", "attack_card": "7H"},
	} {
		if Validate(msg) == nil {
			t.Errorf("%v is accepted", msg)
		}
	}
}

func TestValidateSelectDefence(t *testing.T) {
	for _, m := range []Message{{"attack_card": "7H"}, {}, {"attack_card": ""}, {"attack_card": "XX"}, {"attack_card": "7H", "card_index": 1.0}} {
		m["type"], m["card"] = "select_defence", "10H"
		if err, want := Validate(m), len(m) == 3 && m["attack_card"] == "7H"; (err == nil) != want {
			t.Errorf("%v: %v", m, err)
		}
	}
}

func TestValidateUnoPlay(t *testing.T) {
	for _, tt := range []struct {
		fields Message
		ok     bool
	}{
		{Message{"card": "R7a"}, true}, {Message{"card": "Wd", "color": "B"}, true},
		{Message{"card": "AS"}, false}, {Message{"card": "R0b"}, false}, {Message{"card": 7.0}, false},
		{Message{"card": "Wd", "color": ""}, false}, {Message{"card": "Wd", "color": "W"}, false}, {Message{"card": "Wd", "color": 1.0}, false},
	} {
		tt.fields["type"] = TypeUnoPlay
		if err := Validate(tt.fields); (err == nil) != tt.ok {
			t.Errorf("%v: %v", tt.fields, err)
		}
	}
}

func TestValidatePokerRaise(t *testing.T) {
	for _, tt := range []struct {
		amount any
		ok     bool
	}{{1.0, true}, {1500.0, true}, {0.0, false}, {-100.0, false}, {100.5, false}, {1e9, false}, {math.NaN(), false}, {"100", false}, {true, false}, {nil, false}} {
		msg := Message{"type": TypePokerRaise, "amount": tt.amount}
		if err := Validate(msg); (err == nil) != tt.ok {
			t.Errorf("%v: %v", tt.amount, err)
		}
	}
}

func TestValidate_unknownType(t *testing.T) {
	err := Validate(Message{"type": "nope"})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestValidate_extraKey(t *testing.T) {
	err := Validate(Message{
		"type":  "set_ready",
		"ready": true,
		"extra": "x",
	})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestRejectInvalidJSONValueKinds(t *testing.T) {
	for _, value := range []any{nil, map[string]any{"a": 1.0}, []any{"AS"}} {
		if err := rejectInvalidJSONValueKinds(Message{"card": value}); err == nil {
			t.Errorf("%v is accepted", value)
		}
	}
}

func TestDecode(t *testing.T) {
	for _, tt := range []struct {
		msg  Message
		want Command
	}{
		{Message{"type": "set_ready", "ready": "true", "kind": "uno"}, SetReady{Ready: true, Kind: "uno"}},
		{Message{"type": "set_ready", "ready": "false"}, SetReady{}},
		{Message{"type": "play_card", "card": "AS", "card_index": "3"}, PlayCard{Card: "AS", CardIndex: 3}},
		{Message{"type": "poker_raise", "amount": 100.0}, PokerRaise{Amount: 100}},
		{Message{"type": "poker_fold"}, PokerFold{}},
	} {
		if got, err := Decode(tt.msg); err != nil || got != tt.want {
			t.Errorf("%v: %#v, %v, want %#v", tt.msg, got, err, tt.want)
		}
	}
	if got, err := Decode(Message{"type": "poker_raise"}); err == nil {
		t.Errorf("a wrong message became %#v", got)
	}
}

// Validate and the schema must agree about which fields there are and which are required. The JSON of a command has
// the same fields as the message: it is stored in game_events.
func TestValidateFollowsSchema(t *testing.T) {
	values := map[string]any{
		"ready": true, "card": "AS", "attack_card": "10H", "defending_card": "KD", "card_index": 1.0,
		"game_id": "ab", "code": "ABC", "kind": "durak",
		"color": "R", "amount": 100.0,
	}
	cards := map[string]string{TypeUnoPlay: "R7a"} // of the games that have their own
	for _, m := range clientMessages {
		full := Message{"type": m.name}
		for _, f := range m.fields {
			if values[f.name] == nil {
				t.Fatalf("%s: add a value of %q to this test", m.name, f.name)
			}
			full[f.name] = values[f.name]
			if own, ok := cards[m.name]; ok && f.name == "card" {
				full[f.name] = own
			}
		}
		if err := Validate(full); err != nil {
			t.Errorf("%v: %v", full, err)
		}
		command := m.decode(full)
		data, err := json.Marshal(command)
		if err != nil {
			t.Fatal(err)
		}
		stored := Message{}
		if err := json.Unmarshal(data, &stored); err != nil {
			t.Fatal(err)
		}
		stored["type"] = command.Type()
		if !maps.Equal(stored, full) {
			t.Errorf("%v became %v", full, stored)
		}
		for _, f := range m.fields {
			without := maps.Clone(full)
			delete(without, f.name)
			if err := Validate(without); (err == nil) != f.optional {
				t.Errorf("%s without %q: optional is %t, but the error is %v", m.name, f.name, f.optional, err)
			}
		}
	}
}
