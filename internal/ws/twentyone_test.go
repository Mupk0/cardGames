package ws

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/store/storetest"
	"github.com/gorilla/websocket"
)

func readTwentyOne(t *testing.T, c *websocket.Conn) message.TwentyOneState {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var msg message.TwentyOneState
		if json.Unmarshal(raw, &msg) == nil && msg.Type == message.TypeTwentyOneState {
			return msg
		}
	}
}

// Players find each other, and their moves reach the game.
func TestTwentyOneOverTheConnection(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	conns := map[string]*websocket.Conn{}
	for _, rating := range []int{1500, 2500} { // in Durak, so it does not matter here
		id := repo.AddUser(rating)
		conns[id] = dial(t, url, id)
		send(t, conns[id], `{"type":"set_ready","ready":true,"kind":"twenty_one"}`)
	}
	var state message.TwentyOneState
	for id, c := range conns {
		if state = readTwentyOne(t, c); len(state.Hand) != 2 || len(state.Players) != 2 || state.Deal != 1 {
			t.Fatalf("%s got %+v", id, state)
		}
	}
	player := state.CurrentPlayer
	if player == state.DealerID {
		t.Fatal("the dealer moves first")
	}
	send(t, conns[player], `{"type":"stand"}`)
	for id, c := range conns {
		if state = readTwentyOne(t, c); state.CurrentPlayer != state.DealerID {
			t.Errorf("%s got %+v", id, state)
		}
	}
	send(t, conns[player], `{"type":"take_card"}`)
	readUntil(t, conns[player], "the refusal", func(m lobbyMessage) bool { return m.Type == "error" && m.Message == "It is not your turn" })
}
