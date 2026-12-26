package play

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/db"
	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/tasks"
	"github.com/google/uuid"
)

var (
	conns = &fakeConns{inboxes: make(map[string]*inbox)}
	svc   = newTestService()
)

func newTestService() *Service {
	return New(Config{
		Repo: repo, Players: repo, Connections: conns,
		Tasks: tasks.NewGroup(context.Background()), TurnTimeout: 30 * time.Second,
	})
}

// fakeConns keeps the messages sent to connected players instead of a WebSocket.
type fakeConns struct {
	mu      sync.Mutex
	inboxes map[string]*inbox
}

type inbox struct{ messages chan []byte }

func (f *fakeConns) get(playerID string) *inbox {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.inboxes[playerID]
}

func (f *fakeConns) IsConnected(playerID string) bool { return f.get(playerID) != nil }

func (f *fakeConns) Send(_ context.Context, playerID string, msg any) {
	if in := f.get(playerID); in != nil {
		b, err := json.Marshal(msg)
		if err != nil {
			panic(err)
		}
		in.messages <- b
	}
}

func (f *fakeConns) SendError(ctx context.Context, playerID string, err error) {
	f.Send(ctx, playerID, map[string]string{"type": "error", "message": apperr.From(err).Message})
}

// attachConn makes the player connected until the end of the test.
func attachConn(t *testing.T, playerID string) *inbox {
	t.Helper()
	in := &inbox{messages: make(chan []byte, 100)}
	conns.mu.Lock()
	conns.inboxes[playerID] = in
	conns.mu.Unlock()
	t.Cleanup(func() {
		conns.mu.Lock()
		defer conns.mu.Unlock()
		delete(conns.inboxes, playerID)
	})
	return in
}

// next returns the next message sent to the player.
func (in *inbox) next(t *testing.T) []byte {
	t.Helper()
	select {
	case b := <-in.messages:
		return b
	case <-time.After(3 * time.Second):
		t.Fatal("no message received")
		return nil
	}
}

// readState returns the next game_state message, failing on timeout.
func readState(t *testing.T, in *inbox) message.GameState {
	t.Helper()
	for {
		var msg message.GameState
		if json.Unmarshal(in.next(t), &msg) == nil && msg.Type == "game_state" {
			return msg
		}
	}
}

// readError returns the text of the next message, which must be an error.
// wantFinishReason skips the states before the final one.
func wantFinishReason(t *testing.T, in *inbox, want string) {
	t.Helper()
	for {
		if msg := readState(t, in); msg.Finished {
			if msg.FinishReason != want {
				t.Errorf("finish reason = %q, want %q", msg.FinishReason, want)
			}
			return
		}
	}
}

func readError(t *testing.T, in *inbox) string {
	t.Helper()
	raw := in.next(t)
	var msg struct{ Type, Message string }
	if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != "error" {
		t.Fatalf("reply = %s, want an error", raw)
	}
	return msg.Message
}

type stats struct{ wins, losses, rating int }

// createGame saves a game in the attack phase; hearts are trumps.
func createGame(t *testing.T, attackerHand, defenderHand, deck []string) (gameID, attacker, defender string) {
	t.Helper()
	attacker, defender = createUser(t), createUser(t)
	gameID = "it-" + uuid.NewString()
	now := time.Now().UTC()
	err := repo.CreateGame(context.Background(), &db.GameModel{
		ID: gameID, TrumpCard: "2H", Phase: gameLogic.PhaseAttack, Deck: deck,
		CurrentPlayerID: attacker, AttackerID: attacker, DefenderID: defender,
		StartTime: now, TurnStartTime: now,
		Players: []*db.PlayerModel{{ID: attacker, Hand: attackerHand}, {ID: defender, Hand: defenderHand}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		svc.clearGameState(gameID)
		deleteGame(gameID)
	})
	return gameID, attacker, defender
}

func loadGame(t *testing.T, gameID string) *db.GameModel {
	t.Helper()
	g, err := repo.LoadGame(context.Background(), gameID)
	if err != nil {
		t.Fatal(err)
	}
	return g
}
