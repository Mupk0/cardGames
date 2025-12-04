// Package main is the entry point for the card game server.
// It sets up HTTP routes, WebSocket handlers, and starts the HTTP server.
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

// JSONResponse is a standard JSON response structure for API endpoints.
type JSONResponse struct {
	Status  string      `json:"status"`            // Response status: "ok" or "error"
	Message string      `json:"message,omitempty"` // Error or info message
	Data    interface{} `json:"data,omitempty"`    // Response data payload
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
	mux.HandleFunc("/ws", ws.WebSocketHandler)

	// Protected REST API endpoints
	mux.HandleFunc("/api/new_game", auth.JWTMiddleware(newGameHandler))
	mux.HandleFunc("/api/lobby", auth.JWTMiddleware(lobbyHandler))

	// Serve static web client files
	fs := http.FileServer(http.Dir("./web"))
	mux.Handle("/", fs)

	// Apply CORS middleware
	handler := corsMiddleware(mux)

	log.Printf("✅ Server running on %s", cfg.HTTPAddr)
	log.Fatal(http.ListenAndServe(cfg.HTTPAddr, handler))
}

// corsMiddleware adds CORS headers to allow cross-origin requests.
// This is needed for web clients and mobile apps connecting from different origins.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// newGameHandler handles requests to create or join a new game.
// Requires JWT authentication. Returns the game ID.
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

// lobbyHandler returns the current list of players in the lobby.
// Requires JWT authentication.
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
