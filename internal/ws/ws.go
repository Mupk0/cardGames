package ws

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/lobby"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

const (
	// Time allowed to write a message to the peer
	writeWait = 10 * time.Second
	// Time allowed to read the next pong message from the peer
	pongWait = 60 * time.Second
	// Send pings to peer with this period (must be less than pongWait)
	pingPeriod = (pongWait * 9) / 10
	// Maximum message size allowed from peer
	maxMessageSize = 512
)

// active connections: map[playerID]*websocket.Conn
var conns = struct {
	sync.Mutex
	m map[string]*websocket.Conn
}{m: make(map[string]*websocket.Conn)}

type wsMsg map[string]interface{}

func WsHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		playerID = r.RemoteAddr
	}

	// Validate playerID is not empty
	if playerID == "" {
		log.Println("Invalid player ID")
		conn.Close()
		return
	}

	conns.Lock()
	// Close existing connection if player reconnects
	if oldConn, exists := conns.m[playerID]; exists {
		oldConn.Close()
	}
	conns.m[playerID] = conn
	conns.Unlock()

	// Configure connection
	conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	conn.SetReadLimit(maxMessageSize)

	// Put player in lobby (not ready)
	if err := db.LobbyUpsert(playerID, false, 50); err != nil {
		log.Printf("Error upserting player to lobby: %v", err)
	}
	broadcastLobby()

	// Cleanup on exit
	defer cleanupConnection(playerID)

	// Start ping ticker
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()

	// Start reader goroutine
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					log.Printf("WebSocket read error: %v", err)
				}
				return
			}

			var m wsMsg
			if err := json.Unmarshal(msg, &m); err != nil {
				log.Printf("Error unmarshaling message: %v", err)
				continue
			}

			t, _ := m["type"].(string)
			switch t {
			case "set_ready":
				ready, _ := m["ready"].(bool)
				roundsF, _ := m["rounds"].(float64)
				rounds := int(roundsF)
				if err := db.LobbyUpsert(playerID, ready, rounds); err != nil {
					log.Printf("Error updating lobby status: %v", err)
					continue
				}
				broadcastLobby()
				// try start
				if gid, err := lobby.TryStartGame(); err == nil && gid != "" {
					// notify players in game by reading game model
					gmobj, err := db.LoadGame(gid)
					if err != nil {
						log.Printf("Error loading game: %v", err)
						continue
					}
					// send new_game event to each player if connected
					for _, p := range gmobj.Players {
						notifyNewGame(p.ID, gid)
					}
				}
			case "play_card":
				// not implemented in this simple ws example
			}
		}
	}()

	// Handle ping/pong and connection closure
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			conns.Lock()
			c := conns.m[playerID]
			conns.Unlock()
			if c == nil {
				return
			}
			if err := c.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(writeWait)); err != nil {
				log.Printf("Error sending ping: %v", err)
				return
			}
		}
	}
}

func cleanupConnection(playerID string) {
	conns.Lock()
	if conn, exists := conns.m[playerID]; exists {
		delete(conns.m, playerID)
		conn.Close()
	}
	conns.Unlock()
	
	if err := db.LobbyRemove(playerID); err != nil {
		log.Printf("Error removing player from lobby: %v", err)
	}
	broadcastLobby()
}

func NewGameHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	
	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		http.Error(w, "player_id required", http.StatusBadRequest)
		return
	}
	
	// Try to start a game with ready players
	gid, err := lobby.TryStartGame()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	
	if gid == "" {
		// Create a new empty game with just this player
		gameID := fmt.Sprintf("game_%d", time.Now().UnixNano())
		gmobj := &db.GameModel{ID: gameID, MaxRounds: 50}
		deck := game.GenerateDeck()
		p := &db.PlayerModel{ID: playerID, Hand: make([]string, 0, 5)}
		for i := 0; i < 5 && len(deck) > 0; i++ {
			p.Hand = append(p.Hand, deck[0])
			deck = deck[1:]
		}
		gmobj.Players = append(gmobj.Players, p)
		if err := db.SaveGame(gmobj); err != nil {
			http.Error(w, fmt.Sprintf("Error saving game: %v", err), http.StatusInternalServerError)
			return
		}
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
	
	c.SetWriteDeadline(time.Now().Add(writeWait))
	ev := map[string]interface{}{"type": "new_game", "game_id": gameID}
	b, err := json.Marshal(ev)
	if err != nil {
		log.Printf("Error marshaling new_game event: %v", err)
		return
	}
	
	if err := c.WriteMessage(websocket.TextMessage, b); err != nil {
		log.Printf("Error writing new_game message to %s: %v", playerID, err)
		cleanupConnection(playerID)
	}
}

func broadcastLobby() {
	entries, err := db.LobbyList()
	if err != nil {
		log.Printf("Error getting lobby list: %v", err)
		return
	}
	
	players := make([]map[string]interface{}, 0, len(entries))
	for _, e := range entries {
		players = append(players, map[string]interface{}{
			"id":     e.PlayerID,
			"ready":  e.Ready,
			"rounds": e.Rounds,
		})
	}
	
	ev := map[string]interface{}{"type": "lobby_update", "lobby_players": players}
	b, err := json.Marshal(ev)
	if err != nil {
		log.Printf("Error marshaling lobby_update: %v", err)
		return
	}

	conns.Lock()
	// Create a copy of connections to avoid holding lock during writes
	connsCopy := make(map[string]*websocket.Conn, len(conns.m))
	for k, v := range conns.m {
		connsCopy[k] = v
	}
	conns.Unlock()
	
	// Send to all connections
	for playerID, c := range connsCopy {
		c.SetWriteDeadline(time.Now().Add(writeWait))
		if err := c.WriteMessage(websocket.TextMessage, b); err != nil {
			log.Printf("Error writing lobby_update to %s: %v", playerID, err)
			cleanupConnection(playerID)
		}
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
