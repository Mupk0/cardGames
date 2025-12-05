// Package main is the entry point for the card game server.
// It sets up HTTP routes, WebSocket handlers, and starts the HTTP server.
package main

import (
	"log"
	"net/http"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/example/cardgame-backend/internal/ws"
)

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

	// WebSocket (will check auth in handler)
	mux.HandleFunc("/ws", ws.WebSocketHandler)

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
