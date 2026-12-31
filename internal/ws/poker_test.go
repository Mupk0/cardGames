package ws

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/store/storetest"
	"github.com/gorilla/websocket"
)

func readPoker(t *testing.T, c *websocket.Conn) message.PokerState {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var msg message.PokerState
		if json.Unmarshal(raw, &msg) == nil && msg.Type == message.TypePokerState {
			return msg
		}
	}
}

// All the moves reach the game, as the client sends them.
func TestPokerOverTheConnection(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	conns := map[string]*websocket.Conn{}
	for range 2 {
		id := repo.AddUser(1500)
		conns[id] = dial(t, url, id)
		send(t, conns[id], `{"type":"set_ready","ready":true,"kind":"poker"}`)
	}
	read := func() (state message.PokerState) {
		for _, c := range conns {
			state = readPoker(t, c)
		}
		return state
	}
	state := read()
	mover := conns[state.CurrentPlayer]
	send(t, mover, `{"type":"poker_raise","amount":30}`)
	for {
		_, raw, err := mover.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var refused message.Error
		if json.Unmarshal(raw, &refused) == nil && refused.Type == message.TypeError {
			if refused.Code != apperr.RaiseTooSmall || refused.Params["min"] != 40.0 {
				t.Errorf("error = %+v", refused)
			}
			break
		}
	}
	for _, move := range []string{
		`{"type":"poker_raise","amount":60}`, `{"type":"poker_call"}`, `{"type":"poker_check"}`, `{"type":"poker_check"}`, `{"type":"poker_fold"}`,
	} {
		send(t, conns[state.CurrentPlayer], move)
		state = read()
	}
	if state.Number != 2 || len(state.LastHands) != 1 || state.LastHands[0].Pot != 120 || len(state.LastHands[0].Board) != 4 {
		t.Errorf("state = %+v", state)
	}
}
