//go:build integration

package ws

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/auth"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/game/durak"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/store"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var (
	testDB       *db.DB
	testAccounts *auth.Accounts
	testAuth     *auth.Handlers
)

// Run with `make test-integration`: needs DATABASE_URL pointing to a migrated database.
func TestMain(m *testing.M) {
	var err error
	testDB, err = db.Open(context.Background(), os.Getenv("DATABASE_URL"), db.Options{MaxOpenConns: 25, MaxIdleConns: 25})
	if err != nil {
		panic(err)
	}
	testAccounts = auth.NewAccounts(testDB, 0)
	testAuth = auth.NewHandlers(testAccounts, testJWT, auth.CookieOptions{})
	os.Exit(m.Run())
}

func createUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	username := "it_" + strings.ReplaceAll(id, "-", "")[:16]
	if _, err := testDB.Conn().Exec(`INSERT INTO users (id, username, password_hash) VALUES ($1, $2, 'x')`, id, username); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testDB.Conn().Exec(`DELETE FROM players WHERE id = $1`, id)
		_, _ = testDB.Conn().Exec(`DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

// createGame saves a game in the attack phase; hearts are trumps.
func createGame(t *testing.T, attackerHand, defenderHand, deck []string) (gameID, attacker, defender string) {
	t.Helper()
	attacker, defender = createUser(t), createUser(t)
	gameID = "it-" + uuid.NewString()
	now := time.Now().UTC()
	position, err := json.Marshal(durak.State{
		Players:    []durak.Player{{ID: attacker, Hand: attackerHand}, {ID: defender, Hand: defenderHand}},
		AttackerID: attacker, DefenderID: defender, Phase: durak.PhaseAttack, TrumpCard: "2H", Deck: deck,
	})
	if err != nil {
		t.Fatal(err)
	}
	err = testDB.CreateGame(context.Background(), &db.GameModel{
		ID: gameID, Kind: games.Durak, PlayerIDs: []string{attacker, defender}, Position: position, CurrentPlayerID: attacker,
		StartTime: now, TurnStartTime: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testDB.Conn().Exec(`DELETE FROM games WHERE id = $1`, gameID)
	})
	return gameID, attacker, defender
}

func loadGame(t *testing.T, gameID string) *db.GameModel {
	t.Helper()
	g, err := testDB.LoadGame(context.Background(), gameID)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func loadPosition(t *testing.T, gameID string) (st durak.State) {
	t.Helper()
	if err := json.Unmarshal(loadGame(t, gameID).Position, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

type stats struct{ wins, losses, rating int }

func loadStats(t *testing.T, userID string) (s stats) {
	t.Helper()
	if err := testDB.Conn().QueryRow(`
		SELECT COALESCE(sum(wins), 0), COALESCE(sum(losses), 0), COALESCE(max(rating), 1500) FROM ratings WHERE user_id = $1 AND kind = 'durak'`, userID).Scan(&s.wins, &s.losses, &s.rating); err != nil {
		t.Fatal(err)
	}
	return s
}

// newServer returns a server that works with the database and its address.
func newServer(t *testing.T) (*Server, string) {
	t.Helper()
	return startServer(t, testConfig, store.NewPostgres(testDB, testAccounts))
}

func TestSimultaneousGiveUpCountsOnce(t *testing.T) {
	_, url := newServer(t)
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

func TestReconnectReceivesGameState(t *testing.T) {
	gameID, attacker, _ := createGame(t, []string{"6S", "6C"}, []string{"7S", "9D"}, nil)
	before, _ := newServer(t)
	before.games.Move(context.Background(), attacker, message.Message{"type": message.TypePlayCard, "card": "6S"})
	_, url := newServer(t) // as after a restart: nothing is kept in memory

	for _, name := range []string{"first connection", "reconnection"} {
		c := dial(t, url, attacker)
		msg := readState(t, c)
		if msg.GameID != gameID || len(msg.Hand) != 2 || len(msg.PendingAttacks) != 1 {
			t.Fatalf("%s: unexpected state %+v", name, msg)
		}
		_ = c.Close()
	}
}

// blockSaves makes every attempt to save the game wait until release is called; reading still works.
func blockSaves(t *testing.T, gameID string) (release func()) {
	t.Helper()
	tx, err := testDB.Conn().Begin()
	if err != nil {
		t.Fatal(err)
	}
	release = sync.OnceFunc(func() { _ = tx.Rollback() })
	t.Cleanup(release)
	if _, err := tx.Exec(`SELECT 1 FROM games WHERE id = $1 FOR UPDATE`, gameID); err != nil {
		t.Fatal(err)
	}
	return release
}

func TestShutdownCompletesActions(t *testing.T) {
	srv, url := newServer(t)
	gameID, attacker, defender := createGame(t, []string{"6S", "9D"}, []string{"7S", "8D"}, nil)
	conns := []*websocket.Conn{dial(t, url, attacker), dial(t, url, defender)}
	for _, c := range conns {
		readState(t, c)
	}

	release := blockSaves(t, gameID)
	send(t, conns[0], `{"type":"play_card","card":"6S"}`)
	time.Sleep(200 * time.Millisecond) // the move is being saved

	short, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := srv.Shutdown(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("shutdown = %v, want it to wait for the move", err)
	}
	for _, c := range conns {
		wantClosed(t, c, websocket.CloseServiceRestart)
	}
	_, resp, err := websocket.DefaultDialer.Dial(url, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("new connection during shutdown: %v, %v, want 503", resp, err)
	}

	release()
	long, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(long); err != nil {
		t.Fatal(err)
	}
	if g := loadPosition(t, gameID); !slices.Equal(g.Pending, []string{"6S"}) {
		t.Errorf("pending = %v: the move was lost", g.Pending)
	}
}
