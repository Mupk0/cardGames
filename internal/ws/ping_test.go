package ws

import (
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/store/storetest"
	"github.com/gorilla/websocket"
)

// The tests of this file wait for pings, so they run at the same time.

func pingConfig(pongWait time.Duration) Config {
	cfg := testConfig
	cfg.PongWait = pongWait
	return cfg
}

func TestClientThatAnswersPingsStaysConnected(t *testing.T) {
	t.Parallel()
	repo := storetest.NewMemory()
	_, url := startServer(t, pingConfig(2*time.Second), repo)
	c := dial(t, url, repo.AddUser(1500))
	answer, pings := c.PingHandler(), 0
	c.SetPingHandler(func(data string) error {
		pings++
		if pings == 2 { // later than PongWait: without the first answer the connection would be closed
			send(t, c, `{"type":"get_user_info"}`)
		}
		return answer(data)
	})
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		var msg lobbyMessage
		if err := c.ReadJSON(&msg); err != nil {
			t.Fatalf("after %d pings: %v", pings, err)
		}
		if msg.Type == "user_info" {
			return
		}
	}
}

func TestSilentClientIsDisconnected(t *testing.T) {
	t.Parallel()
	repo := storetest.NewMemory()
	_, url := startServer(t, pingConfig(500*time.Millisecond), repo)
	c := dial(t, url, repo.AddUser(1500))
	c.SetPingHandler(func(string) error { return nil })
	wantClosed(t, c, websocket.CloseAbnormalClosure)
}

// A player who only looks at the page sends nothing, but their access ends as well.
func TestAccessOfIdleClientIsChecked(t *testing.T) {
	t.Parallel()
	t.Run("expired token", func(t *testing.T) {
		t.Parallel()
		repo := storetest.NewMemory()
		_, url := startServer(t, pingConfig(2500*time.Millisecond), repo)
		// The lifetime is counted in whole seconds: this one is over before the first ping, but not before the sign-in
		token, err := newTestJWT(2*time.Second).GenerateToken(repo.AddUser(1500), "test", 1)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := dialToken(t, url, token)
		wantClosed(t, c, CloseCodeTokenExpired)
	})
	t.Run("replaced session", func(t *testing.T) {
		t.Parallel()
		repo := storetest.NewMemory()
		_, url := startServer(t, pingConfig(500*time.Millisecond), repo)
		id := repo.AddUser(1500)
		c := dial(t, url, id)
		repo.ReplaceSession(id)
		wantClosed(t, c, CloseCodeSessionReplaced)
	})
}
