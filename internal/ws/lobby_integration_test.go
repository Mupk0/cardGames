//go:build integration

package ws

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/lobby"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// createPlayer creates a user whose lobby entry and games are deleted after the test.
func createPlayer(t *testing.T, rating int) string {
	t.Helper()
	id := createUser(t)
	if _, err := db.Conn.Exec(`UPDATE users SET rating = $2 WHERE id = $1`, id, rating); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Conn.Exec(`DELETE FROM games WHERE id IN (SELECT game_id FROM game_players WHERE player_id = $1)`, id)
		_ = db.LobbyRemove(context.Background(), id)
	})
	return id
}

// createSearchers puts ready players with the given ratings into the lobby, bypassing WebSocket.
func createSearchers(t *testing.T, ratings ...int) []string {
	t.Helper()
	ids := make([]string, 0, len(ratings))
	for _, rating := range ratings {
		id := createPlayer(t, rating)
		if err := db.LobbyUpsert(context.Background(), id, true); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func lobbyEntry(t *testing.T, playerID string) (db.LobbyEntry, bool) {
	t.Helper()
	entries, err := db.LobbyList(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.PlayerID == playerID {
			return e, true
		}
	}
	return db.LobbyEntry{}, false
}

func activeGame(t *testing.T, playerID string) string {
	t.Helper()
	id, err := db.GetActiveGameForPlayer(context.Background(), playerID)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func tryStartGames(t *testing.T) []string {
	t.Helper()
	ids, err := lobby.TryStartGame()
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func send(t *testing.T, c *websocket.Conn, msg string) {
	t.Helper()
	if err := c.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
		t.Fatal(err)
	}
}

type lobbyMessage struct {
	Type    string
	Message string
	GameID  string `json:"game_id"`
	Players []struct {
		ID     string
		Ready  bool
		Rating int
	} `json:"lobby_players"`
}

// readUntil skips messages until one satisfies the condition.
func readUntil(t *testing.T, c *websocket.Conn, what string, done func(lobbyMessage) bool) lobbyMessage {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("waiting for %s: %v", what, err)
		}
		var msg lobbyMessage
		if json.Unmarshal(raw, &msg) == nil && done(msg) {
			return msg
		}
	}
}

// waitLobby waits for a lobby_update in which the player is absent, waiting or ready.
func waitLobby(t *testing.T, c *websocket.Conn, playerID, want string) {
	t.Helper()
	readUntil(t, c, "player to be "+want, func(m lobbyMessage) bool {
		if m.Type != "lobby_update" {
			return false
		}
		status := "absent"
		for _, p := range m.Players {
			if p.ID == playerID {
				status = "waiting"
				if p.Ready {
					status = "ready"
				}
			}
		}
		return status == want
	})
}

func TestLobbyUpdatesReachOtherPlayers(t *testing.T) {
	url := startServer(t)
	watcherID, playerID := createPlayer(t, 1500), createPlayer(t, 1500)
	watcher := dial(t, url, watcherID)
	waitLobby(t, watcher, watcherID, "waiting")

	player := dial(t, url, playerID)
	waitLobby(t, watcher, playerID, "waiting")
	send(t, player, `{"type":"set_ready","ready":true}`)
	waitLobby(t, watcher, playerID, "ready")
	send(t, player, `{"type":"set_ready","ready":false}`)
	waitLobby(t, watcher, playerID, "waiting")
	send(t, player, `{"type":"leave_lobby"}`)
	waitLobby(t, watcher, playerID, "absent")

	// Losing the connection stops the search as well.
	send(t, player, `{"type":"set_ready","ready":true}`)
	waitLobby(t, watcher, playerID, "ready")
	_ = player.Close()
	waitLobby(t, watcher, playerID, "absent")
	if _, ok := lobbyEntry(t, playerID); ok {
		t.Error("the disconnected player is still in the lobby")
	}
}

func TestReadyPlayersGetGame(t *testing.T) {
	url := startServer(t)
	ids := []string{createPlayer(t, 1500), createPlayer(t, 1510)}
	conns := []*websocket.Conn{dial(t, url, ids[0]), dial(t, url, ids[1])}
	for _, c := range conns {
		send(t, c, `{"type":"set_ready","ready":true}`)
	}

	var gameID string
	for i, c := range conns {
		msg := readUntil(t, c, "new_game", func(m lobbyMessage) bool { return m.Type == "new_game" })
		if i > 0 && msg.GameID != gameID {
			t.Fatalf("players got different games: %s and %s", gameID, msg.GameID)
		}
		gameID = msg.GameID
		if state := readState(t, c); state.GameID != gameID || len(state.Hand) != lobby.InitialCardsPerPlayer || state.DeckSize != 42 {
			t.Errorf("unexpected initial state: %+v", state)
		}
		if _, ok := lobbyEntry(t, ids[i]); ok {
			t.Error("a playing user is still in the lobby")
		}
	}

	g := loadGame(t, gameID)
	if !slices.Contains(ids, g.AttackerID) || !slices.Contains(ids, g.DefenderID) || g.AttackerID == g.DefenderID || g.CurrentPlayerID != g.AttackerID {
		t.Errorf("attacker=%s defender=%s current=%s", g.AttackerID, g.DefenderID, g.CurrentPlayerID)
	}
	cards := slices.Concat(g.Deck, g.Players[0].Hand, g.Players[1].Hand)
	slices.Sort(cards)
	if n := len(slices.Compact(cards)); n != 52 {
		t.Errorf("%d different cards in the game, want 52", n)
	}
	if g.Deck[len(g.Deck)-1] != g.TrumpCard {
		t.Errorf("trump %s is not the last card of the deck", g.TrumpCard)
	}

	send(t, conns[0], `{"type":"set_ready","ready":true}`)
	readUntil(t, conns[0], "refusal", func(m lobbyMessage) bool {
		return m.Type == "error" && strings.Contains(m.Message, "already have an active game")
	})
}

func TestMatchmakingPairs(t *testing.T) {
	t.Run("players who are not ready are skipped", func(t *testing.T) {
		ids := createSearchers(t, 1500, 1500)
		if err := db.LobbyUpsert(context.Background(), ids[1], false); err != nil {
			t.Fatal(err)
		}
		if got := tryStartGames(t); len(got) != 0 {
			t.Errorf("started %v", got)
		}
	})
	t.Run("the closest rating wins, the third player keeps waiting", func(t *testing.T) {
		ids := createSearchers(t, 1500, 1540, 1510)
		if got := tryStartGames(t); len(got) != 1 {
			t.Fatalf("started %v, want one game", got)
		}
		if a, b := activeGame(t, ids[0]), activeGame(t, ids[2]); a == "" || a != b {
			t.Errorf("games of 1500 and 1510: %q and %q, want the same", a, b)
		}
		if e, ok := lobbyEntry(t, ids[1]); !ok || !e.Ready || activeGame(t, ids[1]) != "" {
			t.Errorf("the third player must keep searching: %+v, in lobby: %v", e, ok)
		}
	})
	t.Run("several games start at once", func(t *testing.T) {
		ids := createSearchers(t, 1500, 1900, 1510, 1910)
		if got := tryStartGames(t); len(got) != 2 {
			t.Fatalf("started %v, want two games", got)
		}
		if activeGame(t, ids[0]) != activeGame(t, ids[2]) || activeGame(t, ids[1]) != activeGame(t, ids[3]) {
			t.Error("players were paired with a distant rating")
		}
	})
	t.Run("a player with an active game is removed from the lobby", func(t *testing.T) {
		gameID, busy, _ := createGame(t, []string{"6S"}, []string{"7S"}, nil)
		if err := db.LobbyUpsert(context.Background(), busy, true); err != nil {
			t.Fatal(err)
		}
		ids := createSearchers(t, 1500, 1500)
		if got := tryStartGames(t); len(got) != 1 {
			t.Fatalf("started %v, want one game", got)
		}
		if _, ok := lobbyEntry(t, busy); ok || activeGame(t, busy) != gameID {
			t.Error("the busy player must stay in their game only")
		}
		if a := activeGame(t, ids[0]); a == "" || a != activeGame(t, ids[1]) {
			t.Error("the free players were not paired")
		}
	})
}

func TestConcurrentMatchmakingPairsEveryoneOnce(t *testing.T) {
	ids := createSearchers(t, 1500, 1500, 1500, 1500, 1500, 1500)
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		started []string
	)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := lobby.TryStartGame()
			if err != nil {
				t.Error(err)
			}
			mu.Lock()
			defer mu.Unlock()
			started = append(started, got...)
		}()
	}
	wg.Wait()

	if len(started) != 3 {
		t.Fatalf("started %d games, want 3", len(started))
	}
	for _, id := range ids {
		var games int
		if err := db.Conn.QueryRow(`SELECT count(*) FROM game_players WHERE player_id = $1`, id).Scan(&games); err != nil {
			t.Fatal(err)
		}
		if games != 1 {
			t.Errorf("player is in %d games, want 1", games)
		}
	}
}

func TestSearchTimeIsKeptUntilCancelled(t *testing.T) {
	ctx := context.Background()
	id := createSearchers(t, 1500)[0]
	start, _ := lobbyEntry(t, id)
	set := func(ready bool) time.Time {
		t.Helper()
		if err := db.LobbyUpsert(ctx, id, ready); err != nil {
			t.Fatal(err)
		}
		e, _ := lobbyEntry(t, id)
		return e.SearchStartedAt
	}
	if got := set(true); !got.Equal(start.SearchStartedAt) {
		t.Error("a repeated set_ready must not reset the waiting time")
	}
	set(false)
	if got := set(true); !got.After(start.SearchStartedAt) {
		t.Error("a new search must start from zero")
	}
}

// signIn registers or logs in through the HTTP handler and returns the access token.
func signIn(t *testing.T, h http.HandlerFunc, body map[string]string) (token, refreshToken, userID string) {
	t.Helper()
	b, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(b))))
	var resp struct {
		Data struct {
			Token        string `json:"token"`
			RefreshToken string `json:"refresh_token"`
			UserID       string `json:"user_id"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Data.Token == "" {
		t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
	}
	return resp.Data.Token, resp.Data.RefreshToken, resp.Data.UserID
}

func dialToken(t *testing.T, url, token string) (*websocket.Conn, int) {
	t.Helper()
	c, resp, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": {"Bearer " + token}})
	if err != nil {
		if resp == nil {
			t.Fatal(err)
		}
		return nil, resp.StatusCode
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, resp.StatusCode
}

func wantClosed(t *testing.T, c *websocket.Conn, code int) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			var closeErr *websocket.CloseError
			if !errors.As(err, &closeErr) || closeErr.Code != code {
				t.Errorf("closed with %v, want code %d", err, code)
			}
			return
		}
	}
}

func TestSignInElsewhereEndsConnection(t *testing.T) {
	url := startServer(t)
	creds := map[string]string{"username": "it_" + strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "_"), "password": "test-password"}
	token, _, userID := signIn(t, auth.RegisterHandler, creds)
	t.Cleanup(func() {
		_ = db.LobbyRemove(context.Background(), userID)
		_, _ = db.Conn.Exec(`DELETE FROM players WHERE id = $1`, userID)
		_, _ = db.Conn.Exec(`DELETE FROM users WHERE id = $1`, userID)
	})
	old, _ := dialToken(t, url, token)
	waitLobby(t, old, userID, "waiting")

	// The old connection is closed on its next message even if the new session has not connected yet.
	second, refreshToken, _ := signIn(t, auth.LoginHandler, creds)
	send(t, old, `{"type":"set_ready","ready":true}`)
	wantClosed(t, old, CloseCodeSessionReplaced)
	if _, code := dialToken(t, url, token); code != http.StatusUnauthorized {
		t.Errorf("connecting with the old token: %d, want 401", code)
	}

	// Refreshing keeps the session, so the open connection survives.
	conn, _ := dialToken(t, url, second)
	waitLobby(t, conn, userID, "waiting")
	refreshed, _, _ := signIn(t, auth.RefreshHandler, map[string]string{"refresh_token": refreshToken})
	send(t, conn, `{"type":"set_ready","ready":true}`)
	waitLobby(t, conn, userID, "ready")
	if _, code := dialToken(t, url, refreshed); code != http.StatusSwitchingProtocols {
		t.Errorf("connecting with the refreshed token: %d", code)
	}

	// Connecting from the new session closes the previous connection at once.
	conn, _ = dialToken(t, url, refreshed)
	waitLobby(t, conn, userID, "waiting")
	third, _, _ := signIn(t, auth.LoginHandler, creds)
	if _, code := dialToken(t, url, third); code != http.StatusSwitchingProtocols {
		t.Fatalf("connecting with the third token: %d", code)
	}
	wantClosed(t, conn, CloseCodeSessionReplaced)
}

func TestConnectionRequiresValidToken(t *testing.T) {
	url := startServer(t)
	userID := createUser(t)
	valid, err := auth.GenerateToken(userID, "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	unknownUser, _ := auth.GenerateToken("8c0d2f3e-0000-4000-8000-000000000000", "test", 1)
	for name, token := range map[string]string{"empty": "", "garbage": "abc", "forged": valid[:len(valid)-4] + "AAAA", "unknown user": unknownUser} {
		if _, code := dialToken(t, url, token); code != http.StatusUnauthorized {
			t.Errorf("%s token: %d, want 401", name, code)
		}
	}
}

func TestConnectWithTicket(t *testing.T) {
	creds := map[string]string{"username": "it_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16], "password": "correct-password"}
	url := startServer(t)
	token, _, userID := signIn(t, auth.RegisterHandler, creds)
	t.Cleanup(func() { _, _ = db.Conn.Exec(`DELETE FROM users WHERE id = $1`, userID) })

	requestTicket := func(method, authorization string) (int, string) {
		req := httptest.NewRequest(method, "/api/ws-ticket", nil)
		req.Header.Set("Authorization", authorization)
		rec := httptest.NewRecorder()
		TicketHandler(rec, req)
		var resp struct {
			Data struct {
				Ticket string `json:"ticket"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return rec.Code, resp.Data.Ticket
	}
	connect := func(query string) int {
		c, resp, err := websocket.DefaultDialer.Dial(url+query, nil)
		if err == nil {
			_ = c.Close()
		}
		if resp == nil {
			t.Fatal(err)
		}
		return resp.StatusCode
	}

	code, ticket := requestTicket(http.MethodPost, "Bearer "+token)
	if code != http.StatusOK || ticket == "" || strings.Contains(ticket, token) {
		t.Fatalf("ticket: %d %q", code, ticket)
	}
	if got := connect("?ticket=" + ticket); got != http.StatusSwitchingProtocols {
		t.Errorf("first use: %d", got)
	}
	if got := connect("?ticket=" + ticket); got != http.StatusUnauthorized {
		t.Errorf("second use: %d", got)
	}
	if got := connect("?token=" + token); got != http.StatusUnauthorized {
		t.Errorf("access token in the address: %d", got)
	}
	for _, authorization := range []string{"", "Bearer ", "Bearer abc", token} {
		if code, ticket := requestTicket(http.MethodPost, authorization); code != http.StatusUnauthorized || ticket != "" {
			t.Errorf("Authorization %q: %d", authorization, code)
		}
	}
	if code, _ := requestTicket(http.MethodGet, "Bearer "+token); code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", code)
	}

	// A login elsewhere ends the session that an unused ticket belongs to
	_, unused := requestTicket(http.MethodPost, "Bearer "+token)
	signIn(t, auth.LoginHandler, creds)
	if got := connect("?ticket=" + unused); got != http.StatusUnauthorized {
		t.Errorf("ticket of a replaced session: %d", got)
	}
}
