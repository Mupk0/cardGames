package play

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/game/durak"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/tasks"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/google/uuid"
)

var (
	conns = &fakeConns{inboxes: make(map[string]*inbox)}
	svc   = newTestService()
)

func newTestService() *Service {
	return New(Config{
		Repo: repo, Engines: games.All(), Players: repo, Connections: conns,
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

func loadStats(t *testing.T, userID string) stats {
	t.Helper()
	return loadStatsIn(t, games.Durak, userID)
}

// createGame saves a game in the attack phase; hearts are trumps.
func createGame(t *testing.T, attackerHand, defenderHand, deck []string) (gameID, attacker, defender string) {
	t.Helper()
	attacker, defender = createUser(t), createUser(t)
	if attacker > defender { // the players are sent in the order of their ids: the same one in every run
		attacker, defender = defender, attacker
	}
	gameID = "it-" + uuid.NewString()
	now := time.Now().UTC()
	g := &durakGame{
		GameModel: &db.GameModel{
			ID: gameID, Kind: games.Durak, PlayerIDs: []string{attacker, defender}, CurrentPlayerID: attacker, StartTime: now, TurnStartTime: now,
		},
		durakState: durakState{durak.State{
			Players:    []durak.Player{{ID: attacker, Hand: attackerHand}, {ID: defender, Hand: defenderHand}},
			AttackerID: attacker, DefenderID: defender, Phase: durak.PhaseAttack, TrumpCard: "2H", Deck: deck,
		}},
	}
	if err := repo.CreateGame(context.Background(), g.model(t)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		svc.clearGameState(gameID)
		deleteGame(gameID)
	})
	return gameID, attacker, defender
}

// durakGame is a stored game of Durak with its position.
type durakGame struct {
	*db.GameModel
	durakState
}

// durakState hides State.CurrentPlayerID behind the stored field with the same name.
type durakState struct{ durak.State }

// model returns the game as it is stored.
func (g *durakGame) model(t *testing.T) *db.GameModel {
	t.Helper()
	position, err := json.Marshal(g.State)
	if err != nil {
		t.Fatal(err)
	}
	stored := *g.GameModel
	stored.Position = position
	return &stored
}

func (g *durakGame) handOf(playerID string) []string {
	for _, p := range g.Players {
		if p.ID == playerID {
			return p.Hand
		}
	}
	return nil
}

func loadGame(t *testing.T, gameID string) *durakGame {
	t.Helper()
	stored, err := repo.LoadGame(context.Background(), gameID)
	if err != nil {
		t.Fatal(err)
	}
	g := &durakGame{GameModel: stored}
	if err := json.Unmarshal(stored.Position, &g.State); err != nil {
		t.Fatal(err)
	}
	return g
}

// loadForPlay loads a game as the service does.
func loadForPlay(t *testing.T, gameID string) *game {
	t.Helper()
	g, err := svc.loadGame(context.Background(), gameID)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func saveGame(t *testing.T, g *durakGame) {
	t.Helper()
	if err := repo.SaveGame(context.Background(), g.model(t), db.GameEvent{Action: "test"}); err != nil {
		t.Fatal(err)
	}
}

// The commands of Durak.

func playCard(ctx context.Context, s *Service, playerID, card, attackCard string) {
	command := message.Message{"type": message.TypePlayCard, "card": card}
	if attackCard != "" {
		command["attack_card"] = attackCard
	}
	s.Move(ctx, playerID, command)
}

func selectDefence(ctx context.Context, s *Service, playerID, card, attackCard string) {
	s.Move(ctx, playerID, message.Message{"type": message.TypeSelectDefence, "card": card, "attack_card": attackCard})
}

func unselectCard(ctx context.Context, s *Service, playerID, card string) {
	s.Move(ctx, playerID, message.Message{"type": message.TypeUnselectCard, "card": card})
}

func endTurn(ctx context.Context, s *Service, playerID string) {
	s.Move(ctx, playerID, message.Message{"type": message.TypeEndTurn})
}

func pickUp(ctx context.Context, s *Service, playerID string) {
	s.Move(ctx, playerID, message.Message{"type": message.TypePickup})
}

// metric returns the value of a metric, given with its labels.
func metric(t *testing.T, series string) float64 {
	t.Helper()
	rec := httptest.NewRecorder()
	telemetry.MetricsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	_, rest, ok := strings.Cut(rec.Body.String(), "\n"+series+" ")
	value, _, _ := strings.Cut(rest, "\n")
	n, err := strconv.ParseFloat(value, 64)
	if !ok || err != nil {
		t.Fatalf("no %s in the metrics: %v", series, err)
	}
	return n
}
