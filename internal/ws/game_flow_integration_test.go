//go:build integration

package ws

import (
	"context"
	"encoding/json"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gameLogic "github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/lobby"
	"github.com/gorilla/websocket"
)

// table is a game prepared for a rule test: hearts are trumps, both players are connected.
type table struct {
	t                  *testing.T
	id                 string
	attacker, defender string
	attackerConn       *websocket.Conn
	defenderConn       *websocket.Conn
}

// setup describes the initial position; zero values mean the attack phase and an empty table.
type setup struct {
	attacker, defender, deck, pending []string
	phase                             gameLogic.GamePhase
	table                             map[string]string
}

func newTable(t *testing.T, s setup) *table {
	t.Helper()
	id, attacker, defender := createGame(t, s.attacker, s.defender, s.deck)
	g := loadGame(t, id)
	g.PendingAttacks = s.pending
	g.TableCards = s.table
	if s.phase != "" && s.phase != gameLogic.PhaseAttack {
		g.Phase = s.phase
		g.CurrentPlayerID = defender
	}
	if err := db.SaveGame(context.Background(), g); err != nil {
		t.Fatal(err)
	}
	ensureGameStateInitialized(id, g)
	return &table{t, id, attacker, defender, attachConn(t, attacker), attachConn(t, defender)}
}

// attachConn registers a live socket for the player without running WebSocketHandler, so handlers can
// be called directly and their replies read back.
func attachConn(t *testing.T, playerID string) *websocket.Conn {
	t.Helper()
	serverConn := make(chan *websocket.Conn, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
		}
		serverConn <- c
	}))
	t.Cleanup(s.Close)
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(s.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	conn := <-serverConn
	connections.Lock()
	connections.connections[playerID] = &SafeConnect{Conn: conn}
	connections.Unlock()
	t.Cleanup(func() {
		connections.Lock()
		delete(connections.connections, playerID)
		connections.Unlock()
		_ = client.Close()
		_ = conn.Close()
	})
	return client
}

func (tb *table) play(playerID, card, attackCard string) {
	msg := WebSocketMessage{"type": "play_card", "card": card}
	if attackCard != "" {
		msg["attack_card"] = attackCard
	}
	handlePlayCard(context.Background(), playerID, msg)
}

func (tb *table) load() *db.GameModel {
	tb.t.Helper()
	return loadGame(tb.t, tb.id)
}

func (tb *table) wantHand(playerID string, want ...string) {
	tb.t.Helper()
	got := append([]string{}, findPlayerInGame(tb.load(), playerID).Hand...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		tb.t.Errorf("hand = %v, want %v", got, want)
	}
}

func (tb *table) wantTurn(phase gameLogic.GamePhase, current, attacker string) {
	tb.t.Helper()
	g := tb.load()
	if g.Phase != phase || g.CurrentPlayerID != current || g.AttackerID != attacker {
		tb.t.Errorf("phase=%s current=%s attacker=%s, want %s %s %s", g.Phase, g.CurrentPlayerID, g.AttackerID, phase, current, attacker)
	}
}

func (tb *table) wantFinished(loserID string) {
	tb.t.Helper()
	if g := tb.load(); !g.Finished || g.Phase != gameLogic.PhaseFinished || g.WinnerID != loserID {
		tb.t.Errorf("finished=%v phase=%s loser=%q, want loser %q", g.Finished, g.Phase, g.WinnerID, loserID)
	}
}

// expireTurn runs the timeout check as if the current turn had started elapsed ago.
func (tb *table) expireTurn(elapsed time.Duration) {
	tb.t.Helper()
	g := tb.load()
	g.TurnStartTime = time.Now().UTC().Add(-elapsed)
	if err := db.SaveGame(context.Background(), g); err != nil {
		tb.t.Fatal(err)
	}
	checkGameTimeout(context.Background(), tb.id)
}

// readError returns the text of the next message, which must be an error.
func readError(t *testing.T, c *websocket.Conn) string {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err := c.ReadMessage()
	if err != nil {
		t.Fatalf("no reply: %v", err)
	}
	var msg struct{ Type, Message string }
	if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != "error" {
		t.Fatalf("reply = %s, want an error", raw)
	}
	return msg.Message
}

func TestIllegalActionsAreRejected(t *testing.T) {
	ctx := context.Background()
	attack := setup{attacker: []string{"6S", "6C", "9D"}, defender: []string{"7S", "8D"}, pending: []string{"6S"}}
	emptyTable := setup{attacker: []string{"6S"}, defender: []string{"7S", "8D"}}
	fullAttack := setup{attacker: []string{"6S", "6C", "6D"}, defender: []string{"7S", "8D"}, pending: []string{"6S", "6C"}}
	defend := setup{
		attacker: []string{"9D"}, defender: []string{"7S", "5C", "8D"}, phase: gameLogic.PhaseDefend,
		table: map[string]string{"6S": "", "6C": "7C"},
	}
	pickup := defend
	pickup.phase = gameLogic.PhasePickup

	const attacker, defender = true, false
	play := func(card, attackCard string) func(*table, string) {
		return func(tb *table, id string) { tb.play(id, card, attackCard) }
	}
	endTurn := func(_ *table, id string) { handleEndTurn(ctx, id) }
	takeCards := func(_ *table, id string) { handlePickup(ctx, id) }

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

		{"defend: by the attacker", defend, attacker, play("9D", "6S"), "Not your turn to defend"},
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
		"play_card": func() { handlePlayCard(ctx, id, WebSocketMessage{"card": "6S"}) },
		"end_turn":  func() { handleEndTurn(ctx, id) },
		"pickup":    func() { handlePickup(ctx, id) },
		"give_up":   func() { handleGiveUp(ctx, id) },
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
	if !reflect.DeepEqual(g.PendingAttacks, []string{"6S", "6C"}) || len(g.TableCards) != 0 {
		t.Fatalf("pending=%v table=%v, want two selected cards and an empty table", g.PendingAttacks, g.TableCards)
	}
	tb.wantHand(tb.attacker, "6S", "6C", "9D") // selected cards stay in hand
	tb.wantTurn(gameLogic.PhaseAttack, tb.attacker, tb.attacker)

	handleEndTurn(context.Background(), tb.attacker)
	g = tb.load()
	if len(g.PendingAttacks) != 0 || !reflect.DeepEqual(g.TableCards, map[string]string{"6S": "", "6C": ""}) {
		t.Fatalf("pending=%v table=%v, want both cards on the table", g.PendingAttacks, g.TableCards)
	}
	tb.wantHand(tb.attacker, "9D")
	tb.wantTurn(gameLogic.PhaseDefend, tb.defender, tb.attacker)
}

func TestEndTurnWhenDefenderCannotBeat(t *testing.T) {
	t.Run("the defender must pick up", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"KS", "9D"}, defender: []string{"7S", "8D"}, pending: []string{"KS"}})
		handleEndTurn(context.Background(), tb.attacker)
		tb.wantTurn(gameLogic.PhasePickup, tb.defender, tb.attacker)
	})
	t.Run("the attacker wins with the last card", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"KS"}, defender: []string{"7S", "8D"}, pending: []string{"KS"}})
		handleEndTurn(context.Background(), tb.attacker)
		tb.wantFinished(tb.defender)
	})
}

func TestPartialDefenceKeepsTheTurn(t *testing.T) {
	tb := newTable(t, setup{
		attacker: []string{"9D"}, defender: []string{"7S", "2H", "8D"}, phase: gameLogic.PhaseDefend,
		table: map[string]string{"6S": "", "AC": ""},
	})
	tb.play(tb.defender, "2H", "AC") // the lowest trump beats an ace

	if g := tb.load(); !reflect.DeepEqual(g.TableCards, map[string]string{"6S": "", "AC": "2H"}) || len(g.DiscardedCards) != 0 {
		t.Errorf("table=%v discarded=%v", g.TableCards, g.DiscardedCards)
	}
	tb.wantHand(tb.defender, "7S", "8D")
	tb.wantTurn(gameLogic.PhaseDefend, tb.defender, tb.attacker)
}

func TestSuccessfulDefencePassesTheAttack(t *testing.T) {
	tb := newTable(t, setup{
		attacker: []string{"9D", "10D", "JD", "QD"}, defender: []string{"7S", "8D", "8C", "8S", "KC"},
		deck: []string{"3C", "4C", "5C", "2H"}, phase: gameLogic.PhaseDefend, table: map[string]string{"6S": ""},
	})
	tb.play(tb.defender, "7S", "6S")

	g := tb.load()
	discarded := append([]string{}, g.DiscardedCards...)
	sort.Strings(discarded)
	if len(g.TableCards) != 0 || !reflect.DeepEqual(discarded, []string{"6S", "7S"}) {
		t.Errorf("table=%v discarded=%v", g.TableCards, discarded)
	}
	if g.LastDefendAttack != "6S" || g.LastDefendCard != "7S" {
		t.Errorf("last defended pair = %s/%s", g.LastDefendAttack, g.LastDefendCard)
	}
	if g.CurrentRound != 1 || g.DefenderID != tb.attacker {
		t.Errorf("round=%d defender=%s", g.CurrentRound, g.DefenderID)
	}
	for _, p := range g.Players {
		if len(p.Hand) != MinHandSize {
			t.Errorf("hand size = %d, want %d", len(p.Hand), MinHandSize)
		}
	}
	if !reflect.DeepEqual(g.Deck, []string{"5C", "2H"}) {
		t.Errorf("deck = %v", g.Deck)
	}
	tb.wantTurn(gameLogic.PhaseAttack, tb.defender, tb.defender)
}

func TestPickup(t *testing.T) {
	ctx := context.Background()
	// The defender takes the attack cards and their own; the roles stay the same.
	for _, phase := range []gameLogic.GamePhase{gameLogic.PhaseDefend, gameLogic.PhasePickup} {
		t.Run("from the "+phase.String()+" phase", func(t *testing.T) {
			tb := newTable(t, setup{
				attacker: []string{"9D", "10D", "JD"}, defender: []string{"8D"}, deck: []string{"3C", "4C", "2H"},
				phase: phase, table: map[string]string{"6S": "7S", "6C": "", "6D": ""},
			})
			handlePickup(ctx, tb.defender)

			tb.wantHand(tb.defender, "8D", "6S", "7S", "6C", "6D")
			tb.wantHand(tb.attacker, "9D", "10D", "JD", "3C", "4C")
			tb.wantTurn(gameLogic.PhaseAttack, tb.attacker, tb.attacker)
			if g := tb.load(); len(g.TableCards) != 0 || len(g.DiscardedCards) != 0 || g.CurrentRound != 1 {
				t.Errorf("table=%v discarded=%v round=%d", g.TableCards, g.DiscardedCards, g.CurrentRound)
			}
		})
	}
	t.Run("ends the game when the attacker has no cards", func(t *testing.T) {
		tb := newTable(t, setup{defender: []string{"8D"}, phase: gameLogic.PhaseDefend, table: map[string]string{"6S": ""}})
		handlePickup(ctx, tb.defender)
		tb.wantFinished(tb.defender)
	})
}

func TestTurnTimeout(t *testing.T) {
	ctx := context.Background()
	limit := wsConfig.TurnTimeoutDuration

	t.Run("nothing happens before the limit", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}, pending: []string{"6S"}})
		tb.expireTurn(limit - 5*time.Second)
		if g := tb.load(); len(g.PendingAttacks) != 1 || g.CurrentRound != 0 {
			t.Errorf("pending=%v round=%d", g.PendingAttacks, g.CurrentRound)
		}
		tb.wantTurn(gameLogic.PhaseAttack, tb.attacker, tb.attacker)
	})
	t.Run("the attacker loses the turn but keeps the cards", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"6S", "6C"}, defender: []string{"7S"}, pending: []string{"6S"}})
		tb.expireTurn(limit + time.Second)
		tb.wantHand(tb.attacker, "6S", "6C")
		tb.wantTurn(gameLogic.PhaseAttack, tb.defender, tb.defender)
		g := tb.load()
		if len(g.PendingAttacks) != 0 || g.DefenderID != tb.attacker {
			t.Errorf("pending=%v defender=%s", g.PendingAttacks, g.DefenderID)
		}
		if time.Since(g.TurnStartTime) > limit/2 {
			t.Error("the next player must get a full turn")
		}
	})
	for _, phase := range []gameLogic.GamePhase{gameLogic.PhaseDefend, gameLogic.PhasePickup} {
		t.Run("the defender picks up in the "+phase.String()+" phase", func(t *testing.T) {
			tb := newTable(t, setup{
				attacker: []string{"9D"}, defender: []string{"8D"}, phase: phase,
				table: map[string]string{"6S": "7S", "6C": ""},
			})
			tb.expireTurn(limit + time.Second)
			tb.wantHand(tb.defender, "8D", "6S", "7S", "6C")
			tb.wantTurn(gameLogic.PhaseAttack, tb.attacker, tb.attacker)
			if g := tb.load(); len(g.TableCards) != 0 {
				t.Errorf("table = %v", g.TableCards)
			}
		})
	}
	t.Run("the table is restored after a restart", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"9D"}, defender: []string{"8D"}, phase: gameLogic.PhaseDefend, table: map[string]string{"6S": ""}})
		clearGameState(tb.id)
		tb.expireTurn(limit + time.Second)
		tb.wantHand(tb.defender, "8D", "6S")
	})
	t.Run("a finished game is left alone", func(t *testing.T) {
		tb := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
		handleGiveUp(ctx, tb.attacker)
		handleTurnTimeout(ctx, tb.id)
		checkGameTimeout(ctx, tb.id)
		tb.wantFinished(tb.attacker)
	})
}

func TestAbandonedGame(t *testing.T) {
	ctx := context.Background()
	timeout := wsConfig.TurnTimeoutDuration + time.Second
	hands := func() setup {
		return setup{attacker: []string{"6S", "6C", "6D"}, defender: []string{"7S", "8D", "9D"}}
	}

	t.Run("the absent player loses", func(t *testing.T) {
		tb := newTable(t, hands())
		tb.expireTurn(timeout) // skips the attack
		for _, card := range []string{"7S", "8D"} {
			if tb.load().Finished {
				t.Fatal("finished too early")
			}
			tb.play(tb.defender, card, "")
			handleEndTurn(ctx, tb.defender)
			tb.expireTurn(timeout) // has to pick up
		}
		tb.wantFinished(tb.attacker)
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
		for _, id := range []string{tb.attacker, tb.defender} {
			if got := loadStats(t, id); got != (stats{0, 0, 1500}) {
				t.Errorf("stats = %+v", got)
			}
			if active, err := db.GetActiveGameForPlayer(ctx, id); err != nil || active != "" {
				t.Errorf("active game = %q, %v: the player cannot start a new one", active, err)
			}
		}
	})
	t.Run("a played turn resets the counter", func(t *testing.T) {
		tb := newTable(t, hands())
		tb.expireTurn(timeout) // the attacker misses one turn
		tb.play(tb.defender, "7S", "")
		handleEndTurn(ctx, tb.defender)
		tb.expireTurn(timeout) // and another one
		tb.play(tb.defender, "8D", "")
		handleEndTurn(ctx, tb.defender)
		handlePickup(ctx, tb.attacker) // but then returns
		tb.expireTurn(timeout)         // the defender misses one
		tb.expireTurn(timeout)
		if tb.load().Finished {
			t.Error("the game must go on: the attacker did not miss three turns in a row")
		}
	})
	t.Run("selecting a card is not a played turn", func(t *testing.T) {
		tb := newTable(t, hands())
		tb.play(tb.attacker, "6S", "")
		gs, _ := ensureGameStateInitialized(tb.id, tb.load())
		gs.recordMissedTurn(tb.attacker)
		tb.play(tb.attacker, "6C", "")
		if got := gs.missedTurnCount(tb.attacker); got != 1 {
			t.Errorf("after selecting: missed turns = %d, want 1", got)
		}
		handleEndTurn(ctx, tb.attacker)
		if got := gs.missedTurnCount(tb.attacker); got != 0 {
			t.Errorf("after ending the turn: missed turns = %d, want 0", got)
		}
	})
}

func TestSelectedCardsAreHiddenFromOpponent(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S", "6C"}, defender: []string{"7S", "8D"}})
	tb.play(tb.attacker, "6S", "")

	if msg := readState(t, tb.attackerConn); !reflect.DeepEqual(msg.PendingAttacks, []string{"6S"}) || msg.PendingCount != 1 {
		t.Errorf("attacker sees %v (%d)", msg.PendingAttacks, msg.PendingCount)
	}
	_ = tb.defenderConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err := tb.defenderConn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if s := string(raw); strings.Contains(s, `"6S"`) || !strings.Contains(s, `"pending_attacks":[]`) || !strings.Contains(s, `"pending_attacks_count":1`) {
		t.Errorf("defender receives %s", s)
	}

	handleEndTurn(context.Background(), tb.attacker)
	if msg := readState(t, tb.defenderConn); len(msg.TableCards) != 1 || msg.PendingCount != 0 {
		t.Errorf("after the turn: table %v, pending %d", msg.TableCards, msg.PendingCount)
	}
}

// TestMatchmakerPairsWaitingPlayers checks that a pair is found once the rating window has widened,
// although nothing happens in the lobby meanwhile.
func TestMatchmakerPairsWaitingPlayers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	var conns []*websocket.Conn
	for _, rating := range []int{1500, 1700} {
		id := createUser(t)
		conns = append(conns, attachConn(t, id))
		t.Cleanup(func() {
			_, _ = db.Conn.Exec(`DELETE FROM games WHERE id IN (SELECT game_id FROM game_players WHERE player_id = $1)`, id)
			_ = db.LobbyRemove(context.Background(), id)
		})
		if err := db.LobbyUpsert(ctx, id, true); err != nil {
			t.Fatal(err)
		}
		// A difference of 200 is allowed after 30 seconds.
		if _, err := db.Conn.Exec(`UPDATE lobby SET search_started_at = now() - interval '28 seconds' WHERE player_id = $1`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Conn.Exec(`UPDATE users SET rating = $2 WHERE id = $1`, id, rating); err != nil {
			t.Fatal(err)
		}
	}

	if started, err := lobby.TryStartGame(); err != nil || len(started) != 0 {
		t.Fatalf("started = %v, %v: want no match yet", started, err)
	}
	go func() {
		defer close(stopped)
		runMatchmaker(ctx)
	}()
	defer func() { cancel(); <-stopped }()

	for _, c := range conns {
		_ = c.SetReadDeadline(time.Now().Add(6 * time.Second))
		_, raw, err := c.ReadMessage()
		if err != nil || !strings.Contains(string(raw), `"new_game"`) {
			t.Fatalf("message = %s, %v: want new_game", raw, err)
		}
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
		handleGiveUp(context.Background(), loser)

		tb.wantFinished(loser)
		if l, w := loadStats(t, loser), loadStats(t, winner); l != (stats{0, 1, 1476}) || w != (stats{1, 0, 1524}) {
			t.Errorf("loser %+v, winner %+v", l, w)
		}
		for _, c := range []*websocket.Conn{tb.attackerConn, tb.defenderConn} {
			if msg := readState(t, c); !msg.Finished || msg.Winner != loser {
				t.Errorf("final state: finished=%v winner=%s", msg.Finished, msg.Winner)
			}
		}
	}
}

func TestStateIsPrivate(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D", "KC"}, deck: []string{"3C", "2H"}})
	broadcastGameState(context.Background(), tb.attacker, tb.id)

	_ = tb.attackerConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err := tb.attackerConn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	for _, card := range []string{"7S", "8D", "KC", "3C"} {
		if strings.Contains(string(raw), `"`+card+`"`) {
			t.Errorf("the message reveals %s: %s", card, raw)
		}
	}
	var msg GameStateMessage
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
	handleGetGameState(context.Background(), outsider, tb.id)
	handleGetGameState(context.Background(), outsider, "no-such-game")
	if got := readError(t, conn); got != "Game not found" {
		t.Errorf("reply = %q", got)
	}
}

// TestFullGames plays whole games with simple bots and checks that no card is lost or duplicated.
func TestFullGames(t *testing.T) {
	const maxActions = 1000
	ctx := context.Background()
	for seed := int64(1); seed <= 5; seed++ {
		deck := gameLogic.GenerateDeck()
		sort.Strings(deck)
		rand.New(rand.NewSource(seed)).Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
		id, a, b := createGame(t, deck[:5:5], deck[5:10:10], deck[10:])
		g := loadGame(t, id)
		g.TrumpCard = deck[len(deck)-1]
		if err := db.SaveGame(ctx, g); err != nil {
			t.Fatal(err)
		}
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
func botMove(ctx context.Context, tb *table, g *db.GameModel) {
	trump := gameLogic.GetCardSuit(g.TrumpCard)
	sorted := func(hand []string) []string {
		cards := append([]string{}, hand...)
		weight := func(c string) int {
			w := gameLogic.CardValueOrder[gameLogic.GetCardValue(c)]
			if gameLogic.IsTrump(c, trump) {
				w += 100
			}
			return w
		}
		sort.Slice(cards, func(i, j int) bool {
			if weight(cards[i]) != weight(cards[j]) {
				return weight(cards[i]) < weight(cards[j])
			}
			return cards[i] < cards[j]
		})
		return cards
	}

	switch g.Phase {
	case gameLogic.PhaseAttack:
		if len(g.PendingAttacks) > 0 {
			handleEndTurn(ctx, g.AttackerID)
			return
		}
		tb.play(g.AttackerID, sorted(findPlayerInGame(g, g.AttackerID).Hand)[0], "")
	case gameLogic.PhaseDefend:
		for attackCard, defendCard := range g.TableCards {
			if defendCard != "" {
				continue
			}
			for _, card := range sorted(findPlayerInGame(g, g.DefenderID).Hand) {
				if gameLogic.CanBeat(attackCard, card, trump) {
					tb.play(g.DefenderID, card, attackCard)
					return
				}
			}
		}
		handlePickup(ctx, g.DefenderID)
	case gameLogic.PhasePickup:
		handlePickup(ctx, g.DefenderID)
	}
}

func checkAllCardsPresent(t *testing.T, g *db.GameModel, deck []string) {
	t.Helper()
	cards := append(append([]string{}, g.Deck...), g.DiscardedCards...)
	for _, p := range g.Players {
		cards = append(cards, p.Hand...)
	}
	for attackCard, defendCard := range g.TableCards {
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
