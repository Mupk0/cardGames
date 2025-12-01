package main

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/lobby"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/example/cardgame-backend/internal/ws"
)

// JSON-ответ
type JSONResponse struct {
	Status  string      `json:"status"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

func main() {
	cfg := util.LoadConfig()
	db.InitDB(cfg.DatabaseURL)

	mux := http.NewServeMux()

	// WebSocket
	mux.HandleFunc("/ws", ws.WsHandler)

	// REST API
	mux.HandleFunc("/new_game", newGameHandler)
	mux.HandleFunc("/lobby", lobbyHandler)

	// Раздача встроенного веб-клиента
	fs := http.FileServer(http.Dir("./web"))
	mux.Handle("/", fs)

	// Оборачиваем CORS
	handler := corsMiddleware(mux)

	log.Println("✅ Server running on :8080")
	log.Fatal(http.ListenAndServe(":8080", handler))
}

// ===== CORS Middleware =====
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*") // для iOS
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ===== API Handlers =====
func newGameHandler(w http.ResponseWriter, r *http.Request) {
	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		json.NewEncoder(w).Encode(JSONResponse{Status: "error", Message: "player_id required"})
		return
	}

	gameID, err := ws.CreateNewGameForPlayer(playerID)
	if err != nil {
		json.NewEncoder(w).Encode(JSONResponse{Status: "error", Message: err.Error()})
		return
	}

	json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data: map[string]string{
			"game_id": gameID,
		},
	})
}

func lobbyHandler(w http.ResponseWriter, r *http.Request) {
	lobbyPlayers, err := ws.GetLobbyPlayers()
	if err != nil {
		json.NewEncoder(w).Encode(JSONResponse{Status: "error", Message: err.Error()})
		return
	}
	json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data:   lobbyPlayers,
	})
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
