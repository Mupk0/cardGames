package play

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

const goldenFile = "testdata/durak_messages.golden"

var secondsField = regexp.MustCompile(`"(elapsed_time|turn_elapsed_time)":\d+`)

// TestMessagesOfAGame compares everything that both players and a watcher receive with a saved copy, so a
// change of the code cannot change the messages unnoticed. Run it with UPDATE_GOLDEN=1 to save them again.
func TestMessagesOfAGame(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer

	// play starts a game with these cards and returns a function that records the messages after an action
	play := func(title string, s setup) (*table, func(string, func())) {
		tb := newTable(t, s)
		watcher := createUser(t)
		in := attachConn(t, watcher)
		names := strings.NewReplacer(tb.id, "GAME",
			tb.attacker, "ANN", repo.Username(ctx, tb.attacker), "ann",
			tb.defender, "BOB", repo.Username(ctx, tb.defender), "bob")
		record := func(action string, act func()) {
			act()
			fmt.Fprintf(&out, "## %s\n", action)
			for _, receiver := range []struct {
				name string
				in   *inbox
			}{{"ann", tb.attackerConn}, {"bob", tb.defenderConn}, {"watcher", in}} {
				for len(receiver.in.messages) > 0 {
					raw := secondsField.ReplaceAll(<-receiver.in.messages, []byte(`"$1":0`))
					fmt.Fprintf(&out, "%s: %s\n", receiver.name, names.Replace(string(raw)))
				}
			}
		}
		fmt.Fprintf(&out, "# %s\n", title)
		record("start", func() {
			svc.SendState(ctx, tb.attacker, tb.id)
			svc.SendState(ctx, tb.defender, tb.id)
			svc.Watch(ctx, watcher, tb.id)
		})
		return tb, record
	}
	timeout := svc.turnTimeout + time.Second

	tb, record := play("a game until somebody runs out of cards", setup{
		attacker: []string{"6S", "6C", "9D", "JC", "KD", "7H"}, defender: []string{"7S", "7C", "8D", "10D", "QS", "AS"},
		deck: []string{"8S", "8C", "2H"},
	})
	ann, bob := tb.attacker, tb.defender
	record("ann selects 6S", func() { tb.play(ann, "6S", "") })
	record("ann selects 6C", func() { tb.play(ann, "6C", "") })
	record("ann selects 9D: refused", func() { tb.play(ann, "9D", "") })
	record("ann takes 6C back", func() { unselectCard(ctx, svc, ann, "6C") })
	record("ann ends the turn", func() { endTurn(ctx, svc, ann) })
	record("ann throws 6C in", func() { tb.play(ann, "6C", "") })
	record("bob beats 6S", func() { tb.play(bob, "7S", "6S") })
	record("bob beats 6C with 8D: refused", func() { tb.play(bob, "8D", "6C") })
	record("bob beats 6C", func() { tb.play(bob, "7C", "6C") })
	record("ann selects 7H", func() { tb.play(ann, "7H", "") })
	record("ann attacks with 7H", func() { endTurn(ctx, svc, ann) })
	record("bob picks up", func() { pickUp(ctx, svc, bob) })
	record("ann misses a turn", func() { tb.expireTurn(timeout) })
	record("bob misses a turn", func() { tb.expireTurn(timeout) })
	record("ann attacks with KD", func() { tb.play(ann, "KD", ""); endTurn(ctx, svc, ann) })
	record("bob picks up", func() { pickUp(ctx, svc, bob) })
	record("ann attacks with JC", func() { tb.play(ann, "JC", ""); endTurn(ctx, svc, ann) })
	record("bob picks up", func() { pickUp(ctx, svc, bob) })
	record("ann attacks with 8C", func() { tb.play(ann, "8C", ""); endTurn(ctx, svc, ann) })
	record("bob beats 8C", func() { tb.play(bob, "JC", "8C") })
	record("ann misses a turn after a defence", func() { tb.expireTurn(timeout) })
	record("bob attacks with AS", func() { tb.play(bob, "AS", ""); endTurn(ctx, svc, bob) })
	record("ann beats AS", func() { tb.play(ann, "2H", "AS") })
	record("bob is done", func() { endTurn(ctx, svc, bob) })
	record("ann attacks with the last card", func() { tb.play(ann, "9D", ""); endTurn(ctx, svc, ann) })
	record("bob picks up", func() { pickUp(ctx, svc, bob) })
	tb.wantFinished(bob)

	tb, record = play("giving up with cards on the table", setup{
		attacker: []string{"KS", "KC"}, defender: []string{"7S", "8D"}, deck: []string{"2H"}, pending: []string{"KS"},
	})
	record("ann ends the turn: bob cannot beat the card", func() { endTurn(ctx, svc, tb.attacker) })
	record("ann gives up", func() { svc.GiveUp(ctx, tb.attacker) })

	tb, record = play("a defence with chosen cards", setup{
		attacker: []string{"6S", "6C"}, defender: []string{"7S", "7C", "8D"}, deck: []string{"2H"}, pending: []string{"6S", "6C"},
	})
	record("ann ends the turn", func() { endTurn(ctx, svc, tb.attacker) })
	record("bob chooses 7S: only bob is told", func() { selectDefence(ctx, svc, tb.defender, "7S", "6S") })
	record("bob ends the turn too early", func() { endTurn(ctx, svc, tb.defender) })
	record("bob chooses 7C", func() { selectDefence(ctx, svc, tb.defender, "7C", "6C") })
	record("bob takes 7S back", func() { unselectCard(ctx, svc, tb.defender, "7S") })
	record("bob chooses 7S again", func() { selectDefence(ctx, svc, tb.defender, "7S", "6S") })
	record("bob ends the turn, and the round is over", func() { endTurn(ctx, svc, tb.defender) })
	record("ann gives up", func() { svc.GiveUp(ctx, tb.attacker) })

	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(goldenFile, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := os.ReadFile(goldenFile)
	if err != nil {
		t.Fatal(err)
	}
	got, want := strings.Split(out.String(), "\n"), strings.Split(string(saved), "\n")
	for i := range min(len(got), len(want)) {
		if !sameLine(got[i], want[i]) {
			t.Fatalf("line %d:\n got %s\nwant %s", i+1, got[i], want[i])
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d lines, want %d", len(got), len(want))
	}
}

// sameLine ignores the order of the fields in a message.
func sameLine(a, b string) bool {
	if a == b {
		return true
	}
	receiverA, a, _ := strings.Cut(a, ": ")
	receiverB, b, _ := strings.Cut(b, ": ")
	var x, y any
	if receiverA != receiverB || json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return false
	}
	return fmt.Sprint(x) == fmt.Sprint(y) // maps are printed in the order of their keys
}
