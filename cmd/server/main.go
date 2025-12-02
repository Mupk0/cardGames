package main

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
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
	
	// Reset all connections on server startup
	if err := db.ResetAllConnections(); err != nil {
		log.Printf("Warning: Failed to reset connections: %v", err)
	}

	mux := http.NewServeMux()

	// Public auth endpoints
	mux.HandleFunc("/api/register", auth.RegisterHandler)
	mux.HandleFunc("/api/login", auth.LoginHandler)

	// Protected auth endpoints
	mux.HandleFunc("/api/me", auth.JWTMiddleware(auth.MeHandler))
	mux.HandleFunc("/api/active_game", auth.JWTMiddleware(auth.GetActiveGameHandler))

	// WebSocket (will check auth in handler)
	mux.HandleFunc("/ws", ws.WsHandler)

	// Protected REST API endpoints
	mux.HandleFunc("/api/new_game", auth.JWTMiddleware(newGameHandler))
	mux.HandleFunc("/api/lobby", auth.JWTMiddleware(lobbyHandler))

	// Раздача встроенного веб-клиента
	fs := http.FileServer(http.Dir("./web"))
	mux.Handle("/", fs)

	// Оборачиваем CORS
	handler := corsMiddleware(mux)

	log.Printf("✅ Server running on %s", cfg.HTTPAddr)
	log.Fatal(http.ListenAndServe(cfg.HTTPAddr, handler))
}

// ===== CORS Middleware =====
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*") // для iOS
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ===== API Handlers =====
func newGameHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	
	// Get user ID from JWT (set by middleware)
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(JSONResponse{Status: "error", Message: "Unauthorized"})
		return
	}

	// Use user ID as player ID
	gameID, err := ws.CreateNewGameForPlayer(userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{Status: "error", Message: err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data: map[string]string{
			"game_id": gameID,
		},
	}); err != nil {
		log.Printf("Error encoding response: %v", err)
	}
}

func lobbyHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	
	lobbyPlayers, err := ws.GetLobbyPlayers()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{Status: "error", Message: err.Error()})
		return
	}
	
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data:   lobbyPlayers,
	}); err != nil {
		log.Printf("Error encoding response: %v", err)
	}
}
