//go:build integration

package ws

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	gameLogic "github.com/example/cardgame-backend/internal/game"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// Run with `make test-integration`: needs DATABASE_URL pointing to a migrated database.
func TestMain(m *testing.M) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		panic("DATABASE_URL is required for integration tests")
	}
	db.InitDB(dsn)
	auth.InitJWT(auth.JWTOptions{CurrentSecret: strings.Repeat("t", 32)})
	os.Exit(m.Run())
}

func createUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	username := "it_" + strings.ReplaceAll(id, "-", "")[:16]
	if _, err := db.Conn.Exec(`INSERT INTO users (id, username, password_hash) VALUES ($1, $2, 'x')`, id, username); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Conn.Exec(`DELETE FROM players WHERE id = $1`, id)
		_, _ = db.Conn.Exec(`DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

// createGame saves a game in the attack phase; hearts are trumps.
func createGame(t *testing.T, attackerHand, defenderHand, deck []string) (gameID, attacker, defender string) {
	t.Helper()
	attacker, defender = createUser(t), createUser(t)
	gameID = "it-" + uuid.NewString()
	now := time.Now().UTC()
	err := db.SaveGame(context.Background(), &db.GameModel{
		ID: gameID, TrumpCard: "2H", Phase: gameLogic.PhaseAttack, Deck: deck,
		CurrentPlayerID: attacker, AttackerID: attacker, DefenderID: defender,
		StartTime: now, TurnStartTime: now,
		Players: []*db.PlayerModel{{ID: attacker, Hand: attackerHand}, {ID: defender, Hand: defenderHand}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		clearGameState(gameID)
		_, _ = db.Conn.Exec(`DELETE FROM games WHERE id = $1`, gameID)
	})
	return gameID, attacker, defender
}

func loadGame(t *testing.T, gameID string) *db.GameModel {
	t.Helper()
	g, err := db.LoadGame(context.Background(), gameID)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

type stats struct{ wins, losses, rating int }

func loadStats(t *testing.T, userID string) (s stats) {
	t.Helper()
	if err := db.Conn.QueryRow(`SELECT wins, losses, rating FROM users WHERE id = $1`, userID).Scan(&s.wins, &s.losses, &s.rating); err != nil {
		t.Fatal(err)
	}
	return s
}

func startServer(t *testing.T) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(WebSocketHandler))
	t.Cleanup(s.Close)
	return "ws" + strings.TrimPrefix(s.URL, "http")
}

func dial(t *testing.T, url, userID string) *websocket.Conn {
	t.Helper()
	token, err := auth.GenerateToken(userID, "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := websocket.DefaultDialer.Dial(url+"?token="+token, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// readState returns the next game_state message, failing on timeout.
func readState(t *testing.T, c *websocket.Conn) GameStateMessage {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("no game_state received: %v", err)
		}
		var msg GameStateMessage
		if json.Unmarshal(raw, &msg) == nil && msg.Type == "game_state" {
			return msg
		}
	}
}

func TestGameEndsWhenAttackerRunsOutOfCards(t *testing.T) {
	ctx := context.Background()
	gameID, attacker, defender := createGame(t, []string{"6S", "6C"}, []string{"7S", "7C", "9D"}, nil)

	handlePlayCard(ctx, attacker, WebSocketMessage{"card": "6S"})
	handlePlayCard(ctx, attacker, WebSocketMessage{"card": "6C"})
	handleEndTurn(ctx, attacker)
	handlePlayCard(ctx, defender, WebSocketMessage{"card": "7S", "attack_card": "6S"})
	if loadGame(t, gameID).Finished {
		t.Fatal("game must go on while an attack card is not beaten")
	}

	handlePlayCard(ctx, defender, WebSocketMessage{"card": "7C", "attack_card": "6C"})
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

	handlePlayCard(ctx, attacker, WebSocketMessage{"card": "6S"})
	handleEndTurn(ctx, attacker)
	handlePlayCard(ctx, defender, WebSocketMessage{"card": "7S", "attack_card": "6S"})

	g := loadGame(t, gameID)
	if g.Finished || g.AttackerID != defender {
		t.Fatalf("finished=%v attacker=%q, want the defender to attack next", g.Finished, g.AttackerID)
	}
}

func TestDrawLeavesStatsUnchanged(t *testing.T) {
	ctx := context.Background()
	gameID, attacker, defender := createGame(t, []string{"6S"}, []string{"7S"}, nil)

	handlePlayCard(ctx, attacker, WebSocketMessage{"card": "6S"})
	handleEndTurn(ctx, attacker)
	handlePlayCard(ctx, defender, WebSocketMessage{"card": "7S", "attack_card": "6S"})

	if g := loadGame(t, gameID); !g.Finished || g.WinnerID != "" {
		t.Fatalf("finished=%v loser=%q, want a draw", g.Finished, g.WinnerID)
	}
	for _, id := range []string{attacker, defender} {
		if got, want := loadStats(t, id), (stats{0, 0, 1500}); got != want {
			t.Errorf("stats = %+v, want %+v", got, want)
		}
	}
}

func TestSimultaneousGiveUpCountsOnce(t *testing.T) {
	url := startServer(t)
	for i := 0; i < 10; i++ {
		gameID, a, b := createGame(t, []string{"6S"}, []string{"7S"}, nil)
		conns := []*websocket.Conn{dial(t, url, a), dial(t, url, b)}
		for _, c := range conns {
			readState(t, c) // the connection is served
		}
		for _, c := range conns {
			if err := c.WriteMessage(websocket.TextMessage, []byte(`{"type":"give_up"}`)); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range conns {
			if msg := readState(t, c); !msg.Finished {
				t.Fatalf("expected the final state, got phase %q", msg.Phase)
			}
		}
		time.Sleep(100 * time.Millisecond) // let the losing handler complete

		loser, winner := a, b
		if loadGame(t, gameID).WinnerID == b {
			loser, winner = b, a
		}
		if got, want := loadStats(t, winner), (stats{1, 0, 1524}); got != want {
			t.Fatalf("winner stats = %+v, want %+v", got, want)
		}
		if got, want := loadStats(t, loser), (stats{0, 1, 1476}); got != want {
			t.Fatalf("loser stats = %+v, want %+v", got, want)
		}
	}
}

func TestFinishedGameCannotBeOverwritten(t *testing.T) {
	ctx := context.Background()
	gameID, attacker, _ := createGame(t, []string{"6S"}, []string{"7S"}, nil)
	stale := loadGame(t, gameID)
	if err := finishGame(ctx, gameID, loadGame(t, gameID), attacker); err != nil {
		t.Fatal(err)
	}
	if err := persistGame(ctx, gameID, stale); !errors.Is(err, db.ErrGameFinished) {
		t.Fatalf("err = %v, want ErrGameFinished", err)
	}
	if g := loadGame(t, gameID); !g.Finished || g.WinnerID != attacker {
		t.Fatalf("finished=%v loser=%q: stale save changed the result", g.Finished, g.WinnerID)
	}
}

func TestReconnectReceivesGameState(t *testing.T) {
	url := startServer(t)
	gameID, attacker, _ := createGame(t, []string{"6S", "6C"}, []string{"7S", "9D"}, nil)
	handlePlayCard(context.Background(), attacker, WebSocketMessage{"card": "6S"})
	clearGameState(gameID) // as after a server restart

	for _, name := range []string{"first connection", "reconnection"} {
		c := dial(t, url, attacker)
		msg := readState(t, c)
		if msg.GameID != gameID || len(msg.Hand) != 2 || len(msg.PendingAttacks) != 1 {
			t.Fatalf("%s: unexpected state %+v", name, msg)
		}
		_ = c.Close()
	}
}
