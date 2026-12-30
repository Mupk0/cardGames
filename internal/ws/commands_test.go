package ws

import (
	"testing"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/store/storetest"
	"github.com/gorilla/websocket"
)

// The tests of this file check that commands reach the lobby and the games. What the commands do is tested there.

// finishCommands waits until the commands sent before are carried out: those of one connection go one after another.
// It fails if a message of the unwanted type arrives meanwhile.
func finishCommands(t *testing.T, c *websocket.Conn, unwanted string) {
	t.Helper()
	send(t, c, `{"type":"get_user_info"}`)
	readUntil(t, c, "user_info", func(m lobbyMessage) bool {
		if unwanted != "" && m.Type == unwanted {
			t.Errorf("received %+v", m)
		}
		return m.Type == "user_info"
	})
}

func waitRematch(t *testing.T, c *websocket.Conn, status string) {
	t.Helper()
	readUntil(t, c, "rematch "+status, func(m lobbyMessage) bool { return m.Type == "rematch" && m.Status == status })
}

// startGame returns the connections of two players who have met, and the state that one of them has got.
func startGame(t *testing.T, url string, repo *storetest.Memory) (map[string]*websocket.Conn, message.GameState) {
	t.Helper()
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
	return players, state
}

func TestCancelledInviteCannotBeAccepted(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	host, guest := dial(t, url, repo.AddUser(1500)), dial(t, url, repo.AddUser(1500))
	send(t, host, `{"type":"create_invite"}`)
	invite := readUntil(t, host, "invite", func(m lobbyMessage) bool { return m.Type == "invite" })
	send(t, host, `{"type":"cancel_invite"}`)
	finishCommands(t, host, "")

	send(t, guest, `{"type":"accept_invite","code":"`+invite.Code+`"}`)
	readUntil(t, guest, "the refusal", func(m lobbyMessage) bool {
		if m.Type == "new_game" {
			t.Fatal("the game has begun")
		}
		return m.Type == "error" && m.Code == apperr.InviteNotFound
	})
}

func TestRematchOverTheConnection(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	players, state := startGame(t, url, repo)
	first, second := players[state.AttackerID], players[state.DefenderID]
	send(t, first, `{"type":"give_up"}`)
	for _, c := range players {
		waitLobby(t, c, 2, 0)
	}

	send(t, first, `{"type":"offer_rematch"}`)
	waitRematch(t, first, "offered")
	waitRematch(t, second, "received")
	send(t, second, `{"type":"decline_rematch"}`)
	waitRematch(t, first, "closed")

	send(t, second, `{"type":"offer_rematch"}`)
	waitRematch(t, first, "received")
	send(t, first, `{"type":"offer_rematch"}`)
	if again := nextGame(t, first); again.GameID == state.GameID {
		t.Error("the same game has begun again")
	}
}

func TestGameWithTheBotOverTheConnection(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	c := dial(t, url, repo.AddUser(1500))
	send(t, c, `{"type":"accept_bot","kind":"durak"}`)
	if got := nextGame(t, c); len(got.Hand) == 0 || got.Finished {
		t.Errorf("state = %+v", got)
	}
}

func TestStoppedWatcherGetsNoMoves(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	players, state := startGame(t, url, repo)
	attacker := players[state.AttackerID]
	// The state may be the one of the defender
	send(t, attacker, `{"type":"get_game_state","game_id":"`+state.GameID+`"}`)
	hand := readState(t, attacker).Hand

	watcher := dial(t, url, repo.AddUser(1500))
	watched := func(m lobbyMessage) bool { return m.Type == "watch_state" }
	send(t, watcher, `{"type":"watch_game","game_id":"`+state.GameID+`"}`)
	readUntil(t, watcher, "the game", watched)
	send(t, attacker, `{"type":"play_card","card":"`+hand[0]+`"}`)
	readUntil(t, watcher, "the move", watched)

	send(t, watcher, `{"type":"stop_watching"}`)
	finishCommands(t, watcher, "")
	send(t, attacker, `{"type":"end_turn"}`)
	finishCommands(t, attacker, "error") // the watchers are told about the move before the next command
	finishCommands(t, watcher, "watch_state")
}
