package ws

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/lobby"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

// active connections: map[playerID]*websocket.Conn
var conns = struct {
	sync.Mutex
	m map[string]*websocket.Conn
}{m: make(map[string]*websocket.Conn)}

type wsMsg map[string]interface{}

func WsHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		fmt.Println("upgrade:", err)
		return
	}

	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		playerID = r.RemoteAddr
	}

	conns.Lock()
	conns.m[playerID] = conn
	conns.Unlock()

	// Put player in lobby (not ready)
	db.LobbyUpsert(playerID, false, 50)
	broadcastLobby()

	defer func() {
		conns.Lock()
		delete(conns.m, playerID)
		conns.Unlock()
		db.LobbyRemove(playerID)
		broadcastLobby()
		conn.Close()
	}()

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			fmt.Println("read:", err)
			return
		}
		var m wsMsg
		if err := json.Unmarshal(msg, &m); err != nil {
			continue
		}

		t, _ := m["type"].(string)
		switch t {
		case "set_ready":
			ready, _ := m["ready"].(bool)
			roundsF, _ := m["rounds"].(float64)
			rounds := int(roundsF)
			db.LobbyUpsert(playerID, ready, rounds)
			broadcastLobby()
			// try start
			if gid, err := lobby.TryStartGame(); err == nil && gid != "" {
				// notify players in game by reading game model
				gmobj, _ := db.LoadGame(gid)
				// send new_game event to each player if connected
				for _, p := range gmobj.Players {
					notifyNewGame(p.ID, gid)
				}
			}
		case "play_card":
			// not implemented in this simple ws example
		}
	}
}

func NewGameHandler(w http.ResponseWriter, r *http.Request) {
	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		http.Error(w, "player_id required", 400)
		return
	}
	// simple: call TryStartGame to create game if possible
	gid, err := lobby.TryStartGame()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if gid == "" {
		// create a new empty game with just this player
		gameID := fmt.Sprintf("game_%d", time.Now().UnixNano())
		gmobj := &db.GameModel{ID: gameID, MaxRounds: 50}
		deck := game.GenerateDeck()
		p := &db.PlayerModel{ID: playerID, Hand: []string{}}
		for i := 0; i < 5 && len(deck) > 0; i++ {
			p.Hand = append(p.Hand, deck[0])
			deck = deck[1:]
		}
		gmobj.Players = append(gmobj.Players, p)
		db.SaveGame(gmobj)
		fmt.Fprintf(w, `{"game_id":"%s"}`, gameID)
		return
	}
	fmt.Fprintf(w, `{"game_id":"%s"}`, gid)
}

func notifyNewGame(playerID, gameID string) {
	conns.Lock()
	c := conns.m[playerID]
	conns.Unlock()
	if c == nil {
		return
	}
	ev := map[string]interface{}{"type": "new_game", "game_id": gameID}
	b, _ := json.Marshal(ev)
	c.WriteMessage(websocket.TextMessage, b)
}

func broadcastLobby() {
	entries, _ := db.LobbyList()
	players := []map[string]interface{}{}
	for _, e := range entries {
		players = append(players, map[string]interface{}{"id": e.PlayerID, "ready": e.Ready, "rounds": e.Rounds})
	}
	ev := map[string]interface{}{"type": "lobby_update", "lobby_players": players}
	b, _ := json.Marshal(ev)

	conns.Lock()
	defer conns.Unlock()
	for _, c := range conns.m {
		c.WriteMessage(websocket.TextMessage, b)
	}
}

func CreateNewGameForPlayer(playerID string) (string, error) {
	gameID, err := lobby.TryStartGameForAPI(playerID)
	if err != nil {
		return "", err
	}
	return gameID, nil
}

func GetLobbyPlayers() ([]map[string]interface{}, error) {
	entries, err := db.LobbyList()
	if err != nil {
		return nil, err
	}
	var players []map[string]interface{}
	for _, e := range entries {
		players = append(players, map[string]interface{}{
			"id":     e.PlayerID,
			"ready":  e.Ready,
			"rounds": e.Rounds,
		})
	}
	return players, nil
}
