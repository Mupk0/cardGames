package ws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/store/storetest"
	"github.com/gorilla/websocket"
)

var (
	testJWT    = newTestJWT(0)
	testConfig = Config{
		WriteWait:      10 * time.Second,
		PongWait:       60 * time.Second,
		MaxMessageSize: 512,
		TurnTimeout:    30 * time.Second,
	}
)

func newTestJWT(ttl time.Duration) *auth.JWTService {
	s, err := auth.NewJWTService(auth.JWTOptions{CurrentSecret: strings.Repeat("t", 32), AccessTokenTTL: ttl})
	if err != nil {
		panic(err)
	}
	return s
}

// startServer returns a server without background workers and its address.
func startServer(t *testing.T, cfg Config, repo Repository) (*Server, string) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	srv := NewServer(ctx, cfg, testJWT, repo)
	s := httptest.NewServer(srv)
	t.Cleanup(func() {
		stop()
		short, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(short); err != nil {
			t.Errorf("shutdown: %v", err)
		}
		s.Close()
	})
	return srv, "ws" + strings.TrimPrefix(s.URL, "http")
}

func dial(t *testing.T, url, userID string) *websocket.Conn {
	t.Helper()
	token, err := testJWT.GenerateToken(userID, "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": {"Bearer " + token}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// readState returns the next game_state message, failing on timeout.
func readState(t *testing.T, c *websocket.Conn) message.GameState {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("no game_state received: %v", err)
		}
		var msg message.GameState
		if json.Unmarshal(raw, &msg) == nil && msg.Type == "game_state" {
			return msg
		}
	}
}

func send(t *testing.T, c *websocket.Conn, msg string) {
	t.Helper()
	if err := c.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
		t.Fatal(err)
	}
}

type lobbyMessage struct {
	Type      string
	Message   string
	GameID    string `json:"game_id"`
	Code      string
	Phase     string
	Online    int
	Searching int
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

// waitLobby waits for a lobby_update with these numbers of players.
func waitLobby(t *testing.T, c *websocket.Conn, online, searching int) {
	t.Helper()
	readUntil(t, c, fmt.Sprintf("%d players, %d searching", online, searching), func(m lobbyMessage) bool {
		return m.Type == "lobby_update" && m.Online == online && m.Searching == searching
	})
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

func nextGame(t *testing.T, c *websocket.Conn) message.GameState {
	t.Helper()
	readUntil(t, c, "new_game", func(m lobbyMessage) bool { return m.Type == "new_game" })
	return readState(t, c)
}

// The tests below need no database.

func TestPlayersMeetAndPlay(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	ids := []string{repo.AddUser(1500), repo.AddUser(1510)}
	conns := map[string]*websocket.Conn{}
	for _, id := range ids {
		conns[id] = dial(t, url, id)
		send(t, conns[id], `{"type":"set_ready","ready":"true"}`)
	}
	states := map[string]message.GameState{}
	for _, id := range ids {
		states[id] = nextGame(t, conns[id])
	}
	attacker, defender := states[ids[0]].AttackerID, states[ids[0]].DefenderID
	if states[ids[0]].GameID != states[ids[1]].GameID || attacker == defender {
		t.Fatalf("states = %+v", states)
	}

	send(t, conns[attacker], `{"type":"play_card","card":"`+states[attacker].Hand[0]+`"}`)
	if got := readState(t, conns[attacker]); len(got.PendingAttacks) != 1 {
		t.Errorf("pending = %v", got.PendingAttacks)
	}
	send(t, conns[attacker], `{"type":"unselect_card","card":"`+states[attacker].Hand[0]+`"}`)
	if got := readState(t, conns[attacker]); len(got.PendingAttacks) != 0 {
		t.Errorf("pending after taking the card back = %v", got.PendingAttacks)
	}
	send(t, conns[attacker], `{"type":"play_card","card":"`+states[attacker].Hand[0]+`"}`)
	readState(t, conns[attacker])
	send(t, conns[attacker], `{"type":"end_turn"}`)
	for range 3 { // selected, taken back, selected
		readState(t, conns[defender])
	}
	if got := readState(t, conns[defender]); len(got.TableCards) != 1 || got.CurrentPlayer != defender {
		t.Errorf("after the attack: %+v", got)
	}
	send(t, conns[defender], `{"type":"pickup"}`)
	if got := readState(t, conns[defender]); len(got.Hand) != 7 || got.CurrentPlayer != attacker {
		t.Errorf("after the pickup: %+v", got)
	}

	// A player who reconnects continues the same game.
	_ = conns[attacker].Close()
	conns[attacker] = dial(t, url, attacker)
	if got := readState(t, conns[attacker]); got.GameID != states[attacker].GameID {
		t.Errorf("game after reconnecting = %q", got.GameID)
	}
	// Players in a game are online too, but do not get the numbers.
	watcher := dial(t, url, repo.AddUser(1500))
	waitLobby(t, watcher, 3, 0)
	send(t, conns[defender], `{"type":"get_user_info"}`)
	readUntil(t, conns[defender], "user_info", func(m lobbyMessage) bool {
		if m.Type == "lobby_update" {
			t.Errorf("a player in a game received %+v", m)
		}
		return m.Type == "user_info"
	})
	send(t, conns[attacker], `{"type":"give_up"}`)
	for _, id := range ids {
		for {
			if got := readState(t, conns[id]); got.Finished {
				if got.Winner != attacker {
					t.Errorf("loser = %s, want %s", got.Winner, attacker)
				}
				break
			}
		}
	}

	// After the game they are in the lobby again.
	for _, id := range ids {
		waitLobby(t, conns[id], 3, 0)
	}
	_ = watcher.Close()
	for _, id := range ids {
		waitLobby(t, conns[id], 2, 0)
	}
}

func TestQueries(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	c := dial(t, url, repo.AddUser(1600))
	for request, want := range map[string]string{
		`{"type":"get_user_info"}`:                 `"wins":0,"losses":0,"rating":1600,"ratings":[{"kind":"durak","rating":1600,"wins":0,"losses":0}]`,
		`{"type":"get_active_game"}`:               `"game_id":""`,
		`{"type":"get_game_state","game_id":"42"}`: "Game not found",
		`{"type":"unknown"}`:                       "unknown command",
		`[1]`:                                      "valid JSON",
	} {
		send(t, c, request)
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		for {
			_, raw, err := c.ReadMessage()
			if err != nil {
				t.Fatalf("%s: %v", request, err)
			}
			if strings.Contains(string(raw), "lobby_update") {
				continue
			}
			if strings.Contains(string(raw), `"email"`) {
				t.Errorf("%s: the client does not need the email: %s", request, raw)
			}
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s: reply %s, want %q", request, raw, want)
			}
			break
		}
	}
}

func TestReplacedSessionIsClosed(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	id := repo.AddUser(1500)

	first := dial(t, url, id)
	repo.ReplaceSession(id)
	send(t, first, `{"type":"get_user_info"}`)
	wantClosed(t, first, CloseCodeSessionReplaced)

	// A connection from a new login closes the old one at once.
	token := func(session int64) string {
		s, err := testJWT.GenerateToken(id, "test", session)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if _, code := dialToken(t, url, token(1)); code != http.StatusUnauthorized {
		t.Errorf("old session: %d, want 401", code)
	}
	second, _ := dialToken(t, url, token(2))
	repo.ReplaceSession(id)
	third, _ := dialToken(t, url, token(3))
	wantClosed(t, second, CloseCodeSessionReplaced)
	send(t, third, `{"type":"set_ready","ready":true}`)
	waitLobby(t, third, 1, 1)
}

func TestOnlyTheNewestConnectionPlays(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	conns := map[string]*websocket.Conn{}
	for range 2 {
		id := repo.AddUser(1500)
		conns[id] = dial(t, url, id)
		send(t, conns[id], `{"type":"set_ready","ready":true}`)
	}
	var state message.GameState
	for _, c := range conns {
		state = nextGame(t, c)
	}
	attacker, defender := state.AttackerID, state.DefenderID

	// The second tab gets the game, and the first one is told why it is disconnected
	second := dial(t, url, attacker)
	resumed := readState(t, second)
	if resumed.GameID != state.GameID || resumed.Finished {
		t.Fatalf("state in the second tab = %+v", resumed)
	}
	wantClosed(t, conns[attacker], CloseCodeOpenedElsewhere)

	// The first tab can take the game back, and the game goes on
	first := dial(t, url, attacker)
	resumed = readState(t, first)
	wantClosed(t, second, CloseCodeOpenedElsewhere)
	send(t, first, `{"type":"play_card","card":"`+resumed.Hand[0]+`"}`)
	send(t, first, `{"type":"end_turn"}`)
	readUntil(t, conns[defender], "the attack", func(m lobbyMessage) bool { return m.Type == "game_state" && m.Phase != "attack" })
}

// A move that was on its way when the connection was replaced must not be made.
func TestReplacedConnectionIsNotServed(t *testing.T) {
	repo := storetest.NewMemory()
	srv, url := startServer(t, testConfig, repo)
	id := repo.AddUser(1500)
	watcher, old := dial(t, url, repo.AddUser(1500)), dial(t, url, id)
	waitLobby(t, watcher, 2, 0)

	// The moment after a newer connection has been registered and before the old one is closed
	accepted := make(chan *websocket.Conn, 1)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := srv.upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
		}
		accepted <- c
	}))
	defer other.Close()
	dial(t, "ws"+strings.TrimPrefix(other.URL, "http"), id)
	srv.hub.Add(id, <-accepted, "", 1, "")

	send(t, old, `{"type":"set_ready","ready":true}`)
	wantClosed(t, old, websocket.CloseAbnormalClosure)
	send(t, watcher, `{"type":"set_ready","ready":true}`)
	waitLobby(t, watcher, 2, 1)
}

func TestExpiredTokenClosesConnection(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	token, err := newTestJWT(time.Second).GenerateToken(repo.AddUser(1500), "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	c, code := dialToken(t, url, token)
	if code != http.StatusSwitchingProtocols {
		t.Fatalf("status %d", code)
	}
	time.Sleep(2 * time.Second) // the lifetime is counted in whole seconds
	send(t, c, `{"type":"get_user_info"}`)
	wantClosed(t, c, CloseCodeTokenExpired)
}

func TestMessageRateLimit(t *testing.T) {
	repo := storetest.NewMemory()
	cfg := testConfig
	cfg.MessagesPerSec, cfg.MessageBurst = 0.001, 2
	_, url := startServer(t, cfg, repo)
	c := dial(t, url, repo.AddUser(1500))
	for range 2 + maxRateStrikes {
		send(t, c, `{"type":"get_active_game"}`)
	}
	wantClosed(t, c, CloseCodeRateLimited)
}

func TestConnectionsPerIPLimit(t *testing.T) {
	repo := storetest.NewMemory()
	cfg := testConfig
	cfg.MaxConnPerIP = 1
	_, url := startServer(t, cfg, repo)
	id := repo.AddUser(1500)
	dial(t, url, id)
	token, _ := testJWT.GenerateToken(repo.AddUser(1500), "test", 1)
	if _, code := dialToken(t, url, token); code != http.StatusTooManyRequests {
		t.Errorf("another player: %d, want 429", code)
	}
	dial(t, url, id) // the same player replaces their connection
}

func TestLostConnectionLeavesTheLobby(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	id := repo.AddUser(1500)
	watcher := dial(t, url, repo.AddUser(1500))
	c := dial(t, url, id)
	send(t, c, `{"type":"set_ready","ready":true}`)
	waitLobby(t, watcher, 2, 1)
	_ = c.Close()
	waitLobby(t, watcher, 1, 0)
	dial(t, url, id)
	waitLobby(t, watcher, 2, 0) // the client has to start the search again
}

func TestOriginCheck(t *testing.T) {
	check := newUpgrader([]string{"https://game.example"}, false).CheckOrigin
	for origin, want := range map[string]bool{
		"": true, "https://game.example": true, "http://server.local": true, "https://evil.example": false,
	} {
		r := httptest.NewRequest(http.MethodGet, "http://server.local/ws", nil)
		r.Header.Set("Origin", origin)
		if got := check(r); got != want {
			t.Errorf("origin %q: %v, want %v", origin, got, want)
		}
	}
}

func TestCompression(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		cfg := testConfig
		cfg.Compression = enabled
		repo := storetest.NewMemory()
		_, url := startServer(t, cfg, repo)
		token, err := testJWT.GenerateToken(repo.AddUser(1500), "test", 1)
		if err != nil {
			t.Fatal(err)
		}
		dialer := websocket.Dialer{EnableCompression: true}
		c, resp, err := dialer.Dial(url, http.Header{"Authorization": {"Bearer " + token}})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		if got := strings.Contains(resp.Header.Get("Sec-Websocket-Extensions"), "permessage-deflate"); got != enabled {
			t.Errorf("enabled = %v, negotiated = %v", enabled, got)
		}
		send(t, c, `{"type":"get_user_info"}`)
		readUntil(t, c, "user_info", func(m lobbyMessage) bool { return m.Type == "user_info" })
		if enabled { // a few bytes that become more than the limit
			send(t, c, `{"type":"`+strings.Repeat("a", 50*int(cfg.MaxMessageSize))+`"}`)
			wantClosed(t, c, websocket.CloseMessageTooBig)
		}
	}
}

func TestWatchAGame(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	players := map[string]*websocket.Conn{}
	for range 2 {
		id := repo.AddUser(1500)
		players[id] = dial(t, url, id)
		send(t, players[id], `{"type":"set_ready","ready":true}`)
	}
	var state message.GameState
	for _, c := range players {
		state = nextGame(t, c)
	}

	id := repo.AddUser(1500)
	watcher := dial(t, url, id)
	watched := func(c *websocket.Conn) {
		t.Helper()
		readUntil(t, c, "watch_state", func(m lobbyMessage) bool { return m.Type == "watch_state" && m.GameID == state.GameID })
	}
	send(t, watcher, `{"type":"list_games"}`)
	readUntil(t, watcher, "games", func(m lobbyMessage) bool { return m.Type == "games" })
	send(t, watcher, `{"type":"watch_game","game_id":"`+state.GameID+`"}`)
	watched(watcher)
	send(t, watcher, `{"type":"play_card","card":"AS"}`)
	readUntil(t, watcher, "refusal of a move", func(m lobbyMessage) bool { return m.Type == "error" })

	// A new connection does not go on with it by itself: the page may have been opened anew
	again := dial(t, url, id)
	waitLobby(t, again, 3, 0)
	send(t, players[state.AttackerID], `{"type":"give_up"}`)
	_ = again.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	for {
		_, raw, err := again.ReadMessage()
		if err != nil {
			break
		}
		if strings.Contains(string(raw), "watch_state") {
			t.Fatalf("message = %s", raw)
		}
	}
}
