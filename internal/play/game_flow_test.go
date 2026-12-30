package play

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/game/cards"
	"github.com/Mupk0/cardGames/internal/game/durak"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/google/uuid"
)

// table is a game prepared for a rule test: hearts are trumps, both players are connected.
type table struct {
	t                  *testing.T
	id                 string
	attacker, defender string
	attackerConn       *inbox
	defenderConn       *inbox
}

// setup describes the initial position; zero values mean the attack phase and an empty table.
type setup struct {
	attacker, defender, deck, pending []string
	phase                             durak.GamePhase
	table                             map[string]string
}

func newTable(t *testing.T, s setup) *table {
	t.Helper()
	id, attacker, defender := createGame(t, s.attacker, s.defender, s.deck)
	g := loadGame(t, id)
	g.Pending = s.pending
	g.Table = s.table
	if s.phase != "" && s.phase != durak.PhaseAttack {
		g.Phase = s.phase
		g.CurrentPlayerID = defender
	}
	saveGame(t, g)
	svc.inMemory(id)
	return &table{t, id, attacker, defender, attachConn(t, attacker), attachConn(t, defender)}
}

func (tb *table) play(playerID, card, attackCard string) {
	playCard(context.Background(), svc, playerID, card, attackCard)
}

func (tb *table) load() *durakGame {
	tb.t.Helper()
	return loadGame(tb.t, tb.id)
}

func (tb *table) wantHand(playerID string, want ...string) {
	tb.t.Helper()
	got := append([]string{}, tb.load().handOf(playerID)...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		tb.t.Errorf("hand = %v, want %v", got, want)
	}
}

func (tb *table) wantTurn(phase durak.GamePhase, current, attacker string) {
	tb.t.Helper()
	g := tb.load()
	if g.Phase != phase || g.CurrentPlayerID != current || g.AttackerID != attacker {
		tb.t.Errorf("phase=%s current=%s attacker=%s, want %s %s %s", g.Phase, g.CurrentPlayerID, g.AttackerID, phase, current, attacker)
	}
}

func (tb *table) wantFinished(loserID string) {
	tb.t.Helper()
	if g := tb.load(); !g.Finished || g.CurrentPlayerID != "" || g.WinnerID != loserID {
		tb.t.Errorf("finished=%v current=%q loser=%q, want loser %q", g.Finished, g.CurrentPlayerID, g.WinnerID, loserID)
	}
}

// expireTurn runs the timeout check as if the current turn had started elapsed ago.
func (tb *table) expireTurn(elapsed time.Duration) {
	tb.t.Helper()
	g := tb.load()
	g.TurnStartTime = time.Now().UTC().Add(-elapsed)
	saveGame(tb.t, g)
	svc.checkGameTimeout(context.Background(), tb.id)
}

func TestIllegalActionsAreRejected(t *testing.T) {
	ctx := context.Background()
	attack := setup{attacker: []string{"6S", "6C", "9D"}, defender: []string{"7S", "8D"}, pending: []string{"6S"}}
	emptyTable := setup{attacker: []string{"6S"}, defender: []string{"7S", "8D"}}
	fullAttack := setup{attacker: []string{"6S", "6C", "6D"}, defender: []string{"7S", "8D"}, pending: []string{"6S", "6C"}}
	defend := setup{
		attacker: []string{"9D"}, defender: []string{"7S", "5C", "8D"}, phase: durak.PhaseDefend,
		table: map[string]string{"6S": "", "6C": "7C"},
	}
	pickup := defend
	pickup.phase = durak.PhasePickup

	const attacker, defender = true, false
	play := func(card, attackCard string) func(*table, string) {
		return func(tb *table, id string) { tb.play(id, card, attackCard) }
	}
	endTurn := func(_ *table, id string) { endTurn(ctx, svc, id) }
	takeCards := func(_ *table, id string) { pickUp(ctx, svc, id) }

	tests := []struct {
		name       string
		setup      setup
		byAttacker bool
		act        func(*table, string)
		wantErr    string
	}{
		{"attack: empty card", attack, attacker, play("", ""), "card field is required"},
		{"attack: card not in hand", attack, attacker, play("AS", ""), "You don't have card AS"},
		{"attack: by the defender", attack, defender, play("7S", ""), "Not your turn to attack"},
		{"attack: same card twice", attack, attacker, play("6S", ""), "Card already selected"},
		{"attack: another rank", attack, attacker, play("9D", ""), "same value (rank)"},
		{"attack: more cards than the defender has", fullAttack, attacker, play("6D", ""), "more cards than the defender has (2 cards)"},

		{"defend: thrown in by the attacker with another rank", defend, attacker, play("9D", ""), "same value (rank)"},
		{"defend: attack card not specified", defend, defender, play("7S", ""), "must specify which attack card"},
		{"defend: malformed attack card", defend, defender, play("7S", "XX"), "Invalid attack card"},
		{"defend: attack card not on the table", defend, defender, play("7S", "KS"), "Invalid attack card"},
		{"defend: already beaten card", defend, defender, play("7S", "6C"), "already defended"},
		{"defend: foreign suit", defend, defender, play("8D", "6S"), "Card 8D cannot beat 6S"},
		{"defend: while the pickup is awaited", pickup, defender, play("7S", "6S"), "must pick up cards first"},

		{"end turn: by the defender", attack, defender, endTurn, "Not your turn to end"},
		{"end turn: nothing selected", emptyTable, attacker, endTurn, "No cards selected"},
		{"end turn: in the defend phase", defend, attacker, endTurn, "only end turn during attack phase"},

		{"pickup: by the attacker", defend, attacker, takeCards, "Only defender can pick up"},
		{"pickup: in the attack phase", attack, defender, takeCards, "not in defend or pickup phase"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tb := newTable(t, tt.setup)
			player, conn := tb.defender, tb.defenderConn
			if tt.byAttacker {
				player, conn = tb.attacker, tb.attackerConn
			}
			before := tb.load()
			tt.act(tb, player)
			if got := readError(t, conn); !strings.Contains(got, tt.wantErr) {
				t.Errorf("error = %q, want it to contain %q", got, tt.wantErr)
			}
			if after := tb.load(); !reflect.DeepEqual(before, after) {
				t.Errorf("a rejected action changed the game:\nbefore %+v\nafter  %+v", before, after)
			}
		})
	}
}

func TestActionsOutsideOfGameAreRejected(t *testing.T) {
	ctx := context.Background()
	id := createUser(t)
	conn := attachConn(t, id)
	actions := map[string]func(){
		"play_card": func() { playCard(ctx, svc, id, "6S", "") },
		"unselect":  func() { unselectCard(ctx, svc, id, "6S") },
		"end_turn":  func() { endTurn(ctx, svc, id) },
		"pickup":    func() { pickUp(ctx, svc, id) },
		"give_up":   func() { svc.GiveUp(ctx, id) },
	}
	for name, act := range actions {
		act()
		if got := strings.ToLower(readError(t, conn)); !strings.Contains(got, "active game") {
			t.Errorf("%s: error = %q", name, got)
		}
	}
}

func TestAttackSelectsThenCommitsCards(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S", "6C", "9D"}, defender: []string{"7S", "8D"}})

	tb.play(tb.attacker, "6S", "")
	tb.play(tb.attacker, "6C", "")
	g := tb.load()
	if !reflect.DeepEqual(g.Pending, []string{"6S", "6C"}) || len(g.Table) != 0 {
		t.Fatalf("pending=%v table=%v, want two selected cards and an empty table", g.Pending, g.Table)
	}
	tb.wantHand(tb.attacker, "6S", "6C", "9D") // selected cards stay in hand
	tb.wantTurn(durak.PhaseAttack, tb.attacker, tb.attacker)

	endTurn(context.Background(), svc, tb.attacker)
	g = tb.load()
	if len(g.Pending) != 0 || !reflect.DeepEqual(g.Table, map[string]string{"6S": "", "6C": ""}) {
		t.Fatalf("pending=%v table=%v, want both cards on the table", g.Pending, g.Table)
	}
	tb.wantHand(tb.attacker, "9D")
	tb.wantTurn(durak.PhaseDefend, tb.defender, tb.attacker)
}

func TestSelectedCardCanBeTakenBack(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S", "6C"}, defender: []string{"7S", "8D"}, pending: []string{"6S", "6C"}})
	before := tb.load().TurnStartTime
	unselectCard(context.Background(), svc, tb.attacker, "6S")
	if got := readState(t, tb.attackerConn); !reflect.DeepEqual(got.PendingAttacks, []string{"6C"}) || got.TurnTimeout != 30 {
		t.Errorf("state of the attacker = %+v", got)
	}
	if got := readState(t, tb.defenderConn); got.PendingAttacksCount != 1 {
		t.Errorf("pending count of the defender = %d, want 1", got.PendingAttacksCount)
	}
	tb.wantHand(tb.attacker, "6S", "6C")
	if after := tb.load().TurnStartTime; !after.Equal(before) {
		t.Errorf("the turn started again: %v, was %v", after, before)
	}
}

func TestEndTurnWhenDefenderCannotBeat(t *testing.T) {
	t.Run("the defender must pick up", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"KS", "9D"}, defender: []string{"7S", "8D"}, pending: []string{"KS"}})
		endTurn(context.Background(), svc, tb.attacker)
		tb.wantTurn(durak.PhasePickup, tb.defender, tb.attacker)
		// The attacker must not learn that before the defender has decided.
		if got := readState(t, tb.defenderConn).Phase; got != "pickup" {
			t.Errorf("the defender sees the phase %q", got)
		}
		if got := readState(t, tb.attackerConn).Phase; got != "defend" {
			t.Errorf("the attacker sees the phase %q", got)
		}
	})
	t.Run("the attacker wins with the last card", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"KS"}, defender: []string{"7S", "8D"}, pending: []string{"KS"}})
		endTurn(context.Background(), svc, tb.attacker)
		tb.wantFinished(tb.defender)
	})
}

func TestPartialDefenceKeepsTheTurn(t *testing.T) {
	tb := newTable(t, setup{
		attacker: []string{"9D"}, defender: []string{"7S", "2H", "8D"}, phase: durak.PhaseDefend,
		table: map[string]string{"6S": "", "AC": ""},
	})
	tb.play(tb.defender, "2H", "AC") // the lowest trump beats an ace

	if g := tb.load(); !reflect.DeepEqual(g.Table, map[string]string{"6S": "", "AC": "2H"}) || len(g.Discarded) != 0 {
		t.Errorf("table=%v discarded=%v", g.Table, g.Discarded)
	}
	tb.wantHand(tb.defender, "7S", "8D")
	tb.wantTurn(durak.PhaseDefend, tb.defender, tb.attacker)
}

func TestThrowingInDuringDefence(t *testing.T) {
	tb := newTable(t, setup{
		attacker: []string{"6C", "7D", "9D"}, defender: []string{"7S", "8D", "8C"},
		phase: durak.PhaseDefend, table: map[string]string{"6S": ""},
	})
	g := tb.load()
	g.TurnStartTime = time.Now().UTC().Add(-svc.turnTimeout / 2)
	saveGame(t, g)
	tb.play(tb.attacker, "6C", "")
	tb.wantHand(tb.attacker, "7D", "9D")
	tb.wantTurn(durak.PhaseDefend, tb.defender, tb.attacker)
	g = tb.load()
	if !reflect.DeepEqual(g.Table, map[string]string{"6S": "", "6C": ""}) || len(g.Pending) != 0 {
		t.Errorf("table=%v pending=%v", g.Table, g.Pending)
	}
	if time.Since(g.TurnStartTime) > svc.turnTimeout/4 {
		t.Error("the defender must get a full turn for the new card")
	}

	// The same after the defence, where nobody has to throw in
	tb.play(tb.defender, "7S", "6S")
	tb.play(tb.defender, "8C", "6C")
	tb.wantTurn(durak.PhaseAttack, tb.attacker, tb.attacker)
	tb.expireTurn(svc.turnTimeout + time.Second)
	tb.wantTurn(durak.PhaseAttack, tb.defender, tb.defender)
	tb.wantHand(tb.attacker, "7D", "9D")
}

func TestSuccessfulDefencePassesTheAttack(t *testing.T) {
	tb := newTable(t, setup{
		attacker: []string{"9D", "10D", "JD", "QD"}, defender: []string{"7S", "8D", "8C", "8S", "KC"},
		deck: []string{"3C", "4C", "5C", "6C", "QC", "2H"}, phase: durak.PhaseDefend, table: map[string]string{"6S": ""},
	})
	tb.play(tb.defender, "7S", "6S")
	tb.wantTurn(durak.PhaseAttack, tb.attacker, tb.attacker) // who may throw in more
	endTurn(context.Background(), svc, tb.attacker)

	g := tb.load()
	discarded := append([]string{}, g.Discarded...)
	sort.Strings(discarded)
	if len(g.Table) != 0 || !reflect.DeepEqual(discarded, []string{"6S", "7S"}) {
		t.Errorf("table=%v discarded=%v", g.Table, discarded)
	}
	if g.LastAttack != "6S" || g.LastDefence != "7S" {
		t.Errorf("last defended pair = %s/%s", g.LastAttack, g.LastDefence)
	}
	if g.Round != 1 || g.DefenderID != tb.attacker {
		t.Errorf("round=%d defender=%s", g.Round, g.DefenderID)
	}
	for _, p := range g.Players {
		if len(p.Hand) != durak.MinHandSize {
			t.Errorf("hand size = %d, want %d", len(p.Hand), durak.MinHandSize)
		}
	}
	if !reflect.DeepEqual(g.Deck, []string{"QC", "2H"}) {
		t.Errorf("deck = %v", g.Deck)
	}
	tb.wantTurn(durak.PhaseAttack, tb.defender, tb.defender)
}

func TestPickup(t *testing.T) {
	ctx := context.Background()
	// The defender takes the attack cards and their own; the roles stay the same.
	for _, phase := range []durak.GamePhase{durak.PhaseDefend, durak.PhasePickup} {
		t.Run("from the "+phase.String()+" phase", func(t *testing.T) {
			tb := newTable(t, setup{
				attacker: []string{"9D", "10D", "JD"}, defender: []string{"8D"}, deck: []string{"3C", "4C", "5C", "2H"},
				phase: phase, table: map[string]string{"6S": "7S", "6C": "", "6D": ""},
			})
			pickUp(ctx, svc, tb.defender)

			tb.wantHand(tb.defender, "8D", "6S", "7S", "6C", "6D", "2H")
			tb.wantHand(tb.attacker, "9D", "10D", "JD", "3C", "4C", "5C")
			tb.wantTurn(durak.PhaseAttack, tb.attacker, tb.attacker)
			if g := tb.load(); len(g.Table) != 0 || len(g.Discarded) != 0 || g.Round != 1 {
				t.Errorf("table=%v discarded=%v round=%d", g.Table, g.Discarded, g.Round)
			}
		})
	}
	t.Run("ends the game when the attacker has no cards", func(t *testing.T) {
		tb := newTable(t, setup{defender: []string{"8D"}, phase: durak.PhaseDefend, table: map[string]string{"6S": ""}})
		pickUp(ctx, svc, tb.defender)
		tb.wantFinished(tb.defender)
	})
}

func TestTurnTimeout(t *testing.T) {
	ctx := context.Background()
	limit := svc.turnTimeout

	t.Run("nothing happens before the limit", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}, pending: []string{"6S"}})
		tb.expireTurn(limit - 5*time.Second)
		if g := tb.load(); len(g.Pending) != 1 || g.Round != 0 {
			t.Errorf("pending=%v round=%d", g.Pending, g.Round)
		}
		tb.wantTurn(durak.PhaseAttack, tb.attacker, tb.attacker)
	})
	t.Run("the attacker plays the lowest card", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"9D", "3H", "6S"}, defender: []string{"7S", "8D"}})
		tb.expireTurn(limit + time.Second)
		tb.wantHand(tb.attacker, "9D", "3H")
		tb.wantTurn(durak.PhaseDefend, tb.defender, tb.attacker)
		g := tb.load()
		if !reflect.DeepEqual(g.Table, map[string]string{"6S": ""}) {
			t.Errorf("table = %v", g.Table)
		}
		if time.Since(g.TurnStartTime) > limit/2 {
			t.Error("the next player must get a full turn")
		}
	})
	t.Run("the attacker plays the selected cards", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"6S", "9D", "9C"}, defender: []string{"10D", "8D"}, pending: []string{"9D", "9C"}})
		tb.expireTurn(limit + time.Second)
		tb.wantHand(tb.attacker, "6S")
		if g := tb.load(); !reflect.DeepEqual(g.Table, map[string]string{"9D": "", "9C": ""}) || len(g.Pending) != 0 {
			t.Errorf("table=%v pending=%v", g.Table, g.Pending)
		}
	})
	for _, phase := range []durak.GamePhase{durak.PhaseDefend, durak.PhasePickup} {
		t.Run("the defender picks up in the "+phase.String()+" phase", func(t *testing.T) {
			tb := newTable(t, setup{
				attacker: []string{"9D"}, defender: []string{"8D"}, phase: phase,
				table: map[string]string{"6S": "7S", "6C": ""},
			})
			tb.expireTurn(limit + time.Second)
			tb.wantHand(tb.defender, "8D", "6S", "7S", "6C")
			tb.wantTurn(durak.PhaseAttack, tb.attacker, tb.attacker)
			if g := tb.load(); len(g.Table) != 0 {
				t.Errorf("table = %v", g.Table)
			}
		})
	}
	t.Run("the table is restored after a restart", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"9D"}, defender: []string{"8D"}, phase: durak.PhaseDefend, table: map[string]string{"6S": ""}})
		svc.clearGameState(tb.id)
		tb.expireTurn(limit + time.Second)
		tb.wantHand(tb.defender, "8D", "6S")
	})
	t.Run("a finished game is left alone", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
		svc.GiveUp(ctx, tb.attacker)
		svc.checkGameTimeout(ctx, tb.id)
		tb.wantFinished(tb.attacker)
	})
}

func TestMissedTurnIsReported(t *testing.T) {
	timeout := svc.turnTimeout + time.Second
	// next returns the state and the message after it.
	next := func(t *testing.T, in *inbox) (message.GameState, message.TurnMissed) {
		t.Helper()
		st := readState(t, in)
		var m message.TurnMissed
		if err := json.Unmarshal(in.next(t), &m); err != nil || m.Type != "turn_missed" {
			t.Fatalf("message %+v, %v", m, err)
		}
		return st, m
	}
	want := func(t *testing.T, st message.GameState, m message.TurnMissed, missed int, action string, cards ...string) {
		t.Helper()
		if st.MissedTurns != missed || st.MaxMissedTurns != maxMissedTurns {
			t.Errorf("missed %d of %d, want %d", st.MissedTurns, st.MaxMissedTurns, missed)
		}
		if m.Action != action || !slices.Equal(m.Cards, cards) || m.GameID != st.GameID {
			t.Errorf("message %+v, want %s %v", m, action, cards)
		}
	}

	tb := newTable(t, setup{attacker: []string{"6S", "9D", "QD"}, defender: []string{"7S", "8D", "KC"}})
	tb.expireTurn(timeout)
	st, m := next(t, tb.attackerConn)
	want(t, st, m, 1, message.MissedActionAttack, "6S")
	if got := readState(t, tb.defenderConn); got.MissedTurns != 0 {
		t.Errorf("the opponent's missed turns = %d, want their own", got.MissedTurns)
	}

	tb.play(tb.defender, "7S", "6S")
	if got := readState(t, tb.attackerConn); got.MissedTurns != 1 {
		t.Errorf("missed turns after the opponent's move = %d, want 1", got.MissedTurns)
	}
	readState(t, tb.defenderConn)
	tb.expireTurn(timeout)
	st, m = next(t, tb.attackerConn)
	want(t, st, m, 2, message.MissedActionEndRound)
	readState(t, tb.defenderConn) // and nothing about the attacker's missed turn

	tb.play(tb.defender, "8D", "")
	endTurn(context.Background(), svc, tb.defender)
	for range 2 {
		readState(t, tb.attackerConn)
		readState(t, tb.defenderConn)
	}
	pickUp(context.Background(), svc, tb.attacker)
	if got := readState(t, tb.attackerConn); got.MissedTurns != 0 {
		t.Errorf("missed turns after a move = %d, want 0", got.MissedTurns)
	}

	tb = newTable(t, setup{attacker: []string{"9D"}, defender: []string{"8D"}, phase: durak.PhaseDefend, table: map[string]string{"6S": ""}})
	tb.expireTurn(timeout)
	st, m = next(t, tb.defenderConn)
	want(t, st, m, 1, message.MissedActionPickup)
}

func TestAbandonedGame(t *testing.T) {
	ctx := context.Background()
	timeout := svc.turnTimeout + time.Second
	hands := func() setup {
		return setup{attacker: []string{"6S", "6C", "6D"}, defender: []string{"7S", "8D", "9D", "10D", "JD"}}
	}

	t.Run("the absent player loses", func(t *testing.T) {
		tb := newTable(t, hands())
		tb.expireTurn(timeout) // attacks with 6S
		tb.play(tb.defender, "7S", "6S")
		tb.expireTurn(timeout) // does not throw in: the round is over
		if tb.load().Finished {
			t.Fatal("finished too early")
		}
		tb.play(tb.defender, "8D", "")
		endTurn(ctx, svc, tb.defender)
		tb.expireTurn(timeout) // has to pick up
		tb.wantFinished(tb.attacker)
		wantFinishReason(t, tb.attackerConn, message.FinishReasonMissedTurns)
		wantFinishReason(t, tb.defenderConn, message.FinishReasonMissedTurns)
		if l, w := loadStats(t, tb.attacker), loadStats(t, tb.defender); l.losses != 1 || w.wins != 1 {
			t.Errorf("loser %+v, winner %+v", l, w)
		}
	})
	t.Run("draw when both players left", func(t *testing.T) {
		tb := newTable(t, hands())
		for i := 1; i <= 2*maxMissedTurns-1; i++ {
			if tb.load().Finished {
				t.Fatalf("finished before timeout %d", i)
			}
			tb.expireTurn(timeout)
		}
		tb.wantFinished("")
		wantFinishReason(t, tb.attackerConn, message.FinishReasonMissedTurns)
		for _, id := range []string{tb.attacker, tb.defender} {
			if got := loadStats(t, id); got != (stats{0, 0, 1500}) {
				t.Errorf("stats = %+v", got)
			}
			if active, err := repo.GetActiveGameForPlayer(ctx, id); err != nil || active != "" {
				t.Errorf("active game = %q, %v: the player cannot start a new one", active, err)
			}
		}
	})
	t.Run("a played turn resets the counter", func(t *testing.T) {
		tb := newTable(t, hands())
		tb.expireTurn(timeout) // the attacker misses one turn, 6S is played
		tb.play(tb.defender, "7S", "6S")
		tb.expireTurn(timeout) // and another one: the round is over
		tb.play(tb.defender, "8D", "")
		endTurn(ctx, svc, tb.defender)
		pickUp(ctx, svc, tb.attacker) // but then returns
		tb.expireTurn(timeout)        // the defender misses one
		tb.expireTurn(timeout)
		if tb.load().Finished {
			t.Error("the game must go on: the attacker did not miss three turns in a row")
		}
	})
	t.Run("selecting a card is not a played turn", func(t *testing.T) {
		tb := newTable(t, hands())
		tb.play(tb.attacker, "6S", "")
		gs := svc.inMemory(tb.id)
		gs.recordMissedTurn(tb.attacker)
		tb.play(tb.attacker, "6C", "")
		if got := gs.missedTurnCount(tb.attacker); got != 1 {
			t.Errorf("after selecting: missed turns = %d, want 1", got)
		}
		endTurn(ctx, svc, tb.attacker)
		if got := gs.missedTurnCount(tb.attacker); got != 0 {
			t.Errorf("after ending the turn: missed turns = %d, want 0", got)
		}
	})
}

func TestSelectedCardsAreHiddenFromOpponent(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S", "6C"}, defender: []string{"7S", "8D"}})
	tb.play(tb.attacker, "6S", "")

	if msg := readState(t, tb.attackerConn); !reflect.DeepEqual(msg.PendingAttacks, []string{"6S"}) || msg.PendingAttacksCount != 1 {
		t.Errorf("attacker sees %v (%d)", msg.PendingAttacks, msg.PendingAttacksCount)
	}
	raw := tb.defenderConn.next(t)
	if s := string(raw); strings.Contains(s, `"6S"`) || !strings.Contains(s, `"pending_attacks":[]`) || !strings.Contains(s, `"pending_attacks_count":1`) {
		t.Errorf("defender receives %s", s)
	}

	endTurn(context.Background(), svc, tb.attacker)
	if msg := readState(t, tb.defenderConn); len(msg.TableCards) != 1 || msg.PendingAttacksCount != 0 {
		t.Errorf("after the turn: table %v, pending %d", msg.TableCards, msg.PendingAttacksCount)
	}
}

func TestGiveUp(t *testing.T) {
	// Either player may give up at any moment, not only on their turn.
	for _, byAttacker := range []bool{true, false} {
		tb := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}, deck: []string{"2H"}})
		loser, winner := tb.defender, tb.attacker
		if byAttacker {
			loser, winner = winner, loser
		}
		svc.GiveUp(context.Background(), loser)

		tb.wantFinished(loser)
		if l, w := loadStats(t, loser), loadStats(t, winner); l != (stats{0, 1, 1476}) || w != (stats{1, 0, 1524}) {
			t.Errorf("loser %+v, winner %+v", l, w)
		}
		for _, c := range []*inbox{tb.attackerConn, tb.defenderConn} {
			if msg := readState(t, c); !msg.Finished || msg.Winner != loser || msg.FinishReason != message.FinishReasonGiveUp {
				t.Errorf("final state: finished=%v winner=%s reason=%s", msg.Finished, msg.Winner, msg.FinishReason)
			}
		}
	}
}

func TestFinishReasonOfPlayedGame(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S", "8D"}})
	ctx := context.Background()
	tb.play(tb.attacker, "6S", "")
	if raw := string(tb.attackerConn.next(t)); strings.Contains(raw, "finish_reason") {
		t.Errorf("a reason in an unfinished game: %s", raw)
	}
	endTurn(ctx, svc, tb.attacker)
	tb.play(tb.defender, "7S", "6S")
	tb.wantFinished(tb.defender)
	if svc.snapshotGameStates()[tb.id] != nil {
		t.Error("the finished game is still in memory")
	}
	wantFinishReason(t, tb.attackerConn, message.FinishReasonCards)
	wantFinishReason(t, tb.defenderConn, message.FinishReasonCards)
}

func TestStateIsPrivate(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D", "KC"}, deck: []string{"3C", "2H"}})
	svc.SendState(context.Background(), tb.attacker, tb.id)

	raw := tb.attackerConn.next(t)
	for _, card := range []string{"7S", "8D", "KC", "3C"} {
		if strings.Contains(string(raw), `"`+card+`"`) {
			t.Errorf("the message reveals %s: %s", card, raw)
		}
	}
	var msg message.GameState
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	for _, p := range msg.Players {
		if p.ID == tb.defender && p.HandSize != 3 {
			t.Errorf("opponent hand size = %d, want 3", p.HandSize)
		}
	}

	// An outsider who knows the game ID gets nothing: the next message is the reply to the next request.
	outsider := createUser(t)
	conn := attachConn(t, outsider)
	svc.RequestState(context.Background(), outsider, tb.id)
	svc.RequestState(context.Background(), outsider, "no-such-game")
	if got := readError(t, conn); got != "Game not found" {
		t.Errorf("reply = %q", got)
	}
}

// TestFullGames plays whole games with simple bots and checks that no card is lost or duplicated.
func TestFullGames(t *testing.T) {
	const maxActions = 1000
	ctx := context.Background()
	for seed := int64(1); seed <= 5; seed++ {
		deck := cards.NewDeck("6", "7", "8", "9", "10", "J", "Q", "K", "A")
		sort.Strings(deck)
		rand.New(rand.NewSource(seed)).Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
		id, a, b := createGame(t, deck[:6:6], deck[6:12:12], deck[12:])
		g := loadGame(t, id)
		g.TrumpCard = deck[len(deck)-1]
		saveGame(t, g)
		tb := &table{t: t, id: id, attacker: a, defender: b}

		actions := 0
		for ; !g.Finished && actions < maxActions; actions++ {
			botMove(ctx, tb, g)
			g = tb.load()
			if !g.Finished {
				checkAllCardsPresent(t, g, deck)
			}
			if t.Failed() {
				t.Fatalf("seed %d, action %d: %+v", seed, actions, g)
			}
		}
		if !g.Finished {
			t.Fatalf("seed %d: the game did not finish in %d actions", seed, maxActions)
		}

		sa, sb := loadStats(t, a), loadStats(t, b)
		want := 1
		if g.WinnerID == "" {
			want = 0
		}
		if sa.wins+sb.wins != want || sa.losses+sb.losses != want {
			t.Errorf("seed %d: stats %+v and %+v", seed, sa, sb)
		}
	}
}

// botMove attacks with the lowest card and beats with the lowest suitable one, trumps last.
func botMove(ctx context.Context, tb *table, g *durakGame) {
	trump := cards.Suit(g.TrumpCard)
	sorted := func(hand []string) []string {
		hand = append([]string{}, hand...)
		weight := func(c string) int {
			w := durak.RankOrder[cards.Rank(c)]
			if durak.IsTrump(c, trump) {
				w += 100
			}
			return w
		}
		sort.Slice(hand, func(i, j int) bool {
			if weight(hand[i]) != weight(hand[j]) {
				return weight(hand[i]) < weight(hand[j])
			}
			return hand[i] < hand[j]
		})
		return hand
	}

	switch g.Phase {
	case durak.PhaseAttack:
		if len(g.Pending) > 0 || len(g.Table) > 0 { // selected, or all are beaten
			endTurn(ctx, svc, g.AttackerID)
			return
		}
		tb.play(g.AttackerID, sorted(g.handOf(g.AttackerID))[0], "")
	case durak.PhaseDefend:
		for attackCard, defendCard := range g.Table {
			if defendCard != "" {
				continue
			}
			for _, card := range sorted(g.handOf(g.DefenderID)) {
				if durak.CanBeat(attackCard, card, trump) {
					tb.play(g.DefenderID, card, attackCard)
					return
				}
			}
		}
		pickUp(ctx, svc, g.DefenderID)
	case durak.PhasePickup:
		pickUp(ctx, svc, g.DefenderID)
	}
}

func checkAllCardsPresent(t *testing.T, g *durakGame, deck []string) {
	t.Helper()
	cards := append(append([]string{}, g.Deck...), g.Discarded...)
	for _, p := range g.Players {
		cards = append(cards, p.Hand...)
	}
	for attackCard, defendCard := range g.Table {
		cards = append(cards, attackCard)
		if defendCard != "" {
			cards = append(cards, defendCard)
		}
	}
	want := append([]string{}, deck...)
	sort.Strings(cards)
	sort.Strings(want)
	if !reflect.DeepEqual(cards, want) {
		t.Errorf("cards in play = %v, want the full deck", cards)
	}
}

func TestGameEndsWhenAttackerRunsOutOfCards(t *testing.T) {
	ctx := context.Background()
	gameID, attacker, defender := createGame(t, []string{"6S", "6C"}, []string{"7S", "7C", "9D"}, nil)

	playCard(ctx, svc, attacker, "6S", "")
	playCard(ctx, svc, attacker, "6C", "")
	endTurn(ctx, svc, attacker)
	playCard(ctx, svc, defender, "7S", "6S")
	if loadGame(t, gameID).Finished {
		t.Fatal("game must go on while an attack card is not beaten")
	}

	playCard(ctx, svc, defender, "7C", "6C")
	g := loadGame(t, gameID)
	if !g.Finished || g.WinnerID != defender {
		t.Fatalf("finished=%v loser=%q, want finished with loser %q", g.Finished, g.WinnerID, defender)
	}
	// Both are new players with rating 1500, so K = 48 gives +-24.
	if got, want := loadStats(t, attacker), (stats{1, 0, 1524}); got != want {
		t.Errorf("winner stats = %+v, want %+v", got, want)
	}
	if got, want := loadStats(t, defender), (stats{0, 1, 1476}); got != want {
		t.Errorf("loser stats = %+v, want %+v", got, want)
	}
}

func TestGameContinuesWhenHandsAreRefilled(t *testing.T) {
	ctx := context.Background()
	gameID, attacker, defender := createGame(t, []string{"6S"}, []string{"7S", "9D"}, []string{"3C", "2H"})

	playCard(ctx, svc, attacker, "6S", "")
	endTurn(ctx, svc, attacker)
	playCard(ctx, svc, defender, "7S", "6S")

	g := loadGame(t, gameID)
	if g.Finished || g.AttackerID != defender {
		t.Fatalf("finished=%v attacker=%q, want the defender to attack next", g.Finished, g.AttackerID)
	}
}

func TestDrawLeavesStatsUnchanged(t *testing.T) {
	ctx := context.Background()
	gameID, attacker, defender := createGame(t, []string{"6S"}, []string{"7S"}, nil)

	playCard(ctx, svc, attacker, "6S", "")
	endTurn(ctx, svc, attacker)
	playCard(ctx, svc, defender, "7S", "6S")

	if g := loadGame(t, gameID); !g.Finished || g.WinnerID != "" {
		t.Fatalf("finished=%v loser=%q, want a draw", g.Finished, g.WinnerID)
	}
	for _, id := range []string{attacker, defender} {
		if got, want := loadStats(t, id), (stats{0, 0, 1500}); got != want {
			t.Errorf("stats = %+v, want %+v", got, want)
		}
	}
}

func TestFinishedGameCannotBeOverwritten(t *testing.T) {
	ctx := context.Background()
	gameID, attacker, _ := createGame(t, []string{"6S"}, []string{"7S"}, nil)
	stale := loadForPlay(t, gameID)
	if err := svc.finishGame(ctx, loadForPlay(t, gameID), attacker, message.FinishReasonGiveUp, db.GameEvent{Action: "test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.saveMove(ctx, stale, games.Effect{}, db.GameEvent{Action: "test"}); !errors.Is(err, db.ErrGameFinished) {
		t.Fatalf("err = %v, want ErrGameFinished", err)
	}
	if g := loadGame(t, gameID); !g.Finished || g.WinnerID != attacker {
		t.Fatalf("finished=%v loser=%q: stale save changed the result", g.Finished, g.WinnerID)
	}
}

// TestGameEndedElsewhere: the service remembers the player's game, but it was finished by another process.
func TestGameEndedElsewhere(t *testing.T) {
	ctx := context.Background()
	old := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}})
	old.play(old.attacker, "6S", "")
	g := old.load()
	if len(g.Pending) != 1 {
		t.Fatalf("the move was not made: %+v", g)
	}
	g.Finished = true
	saveGame(t, g)
	next := *g
	next.ID, next.Finished, next.Pending = "it-"+uuid.NewString(), false, nil
	next.Players = []durak.Player{{ID: old.attacker, Hand: []string{"6C", "9C"}}, {ID: old.defender, Hand: []string{"7C"}}}
	if err := repo.CreateGame(ctx, next.model(t)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { deleteGame(next.ID) })
	old.play(old.attacker, "6C", "")
	got := loadGame(t, next.ID)
	if len(got.Pending) != 1 {
		t.Errorf("the move in the new game was not made: %+v", got)
	}
}
