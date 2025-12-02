// Package auth provides HTTP handlers for user authentication endpoints.
package auth

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/example/cardgame-backend/internal/db"
)

// JSONResponse is a standard JSON response structure for API endpoints.
type JSONResponse struct {
	Status  string      `json:"status"`            // Response status: "ok" or "error"
	Message string      `json:"message,omitempty"` // Error or info message
	Data    interface{} `json:"data,omitempty"`    // Response data payload
}

// RegisterHandler handles user registration requests.
// Expects POST request with JSON body containing username, email (optional), and password.
// Returns a JWT token and user info on success.
func RegisterHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Method not allowed",
		})
		return
	}

	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Invalid request body",
		})
		return
	}

	// Create user
	user, err := CreateUser(db.Conn, req.Username, req.Email, req.Password)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: err.Error(),
		})
		return
	}

	// Generate JWT token
	token, err := GenerateToken(user.ID, user.Username)
	if err != nil {
		log.Printf("Error generating token: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to generate token",
		})
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data: map[string]interface{}{
			"token":    token,
			"user_id":  user.ID,
			"username": user.Username,
		},
	})
}

// LoginHandler handles user login requests.
// Expects POST request with JSON body containing username and password.
// Returns a JWT token and user info on successful authentication.
func LoginHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Method not allowed",
		})
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Invalid request body",
		})
		return
	}

	// Authenticate user
	user, err := AuthenticateUser(db.Conn, req.Username, req.Password)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Invalid credentials",
		})
		return
	}

	// Generate JWT token
	token, err := GenerateToken(user.ID, user.Username)
	if err != nil {
		log.Printf("Error generating token: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to generate token",
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data: map[string]interface{}{
			"token":    token,
			"user_id":  user.ID,
			"username": user.Username,
		},
	})
}

// MeHandler returns the current authenticated user's information including statistics.
// Requires JWT authentication via JWTMiddleware.
func MeHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Unauthorized",
		})
		return
	}

	user, err := GetUserByID(db.Conn, userID)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "User not found",
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data: map[string]interface{}{
			"user_id":  user.ID,
			"username": user.Username,
			"email":    user.Email,
			"wins":     user.Wins,
			"losses":   user.Losses,
		},
	})
}

// GetActiveGameHandler returns the active game ID for the current authenticated user.
// Returns null if the user has no active game.
// Requires JWT authentication via JWTMiddleware.
func GetActiveGameHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Unauthorized",
		})
		return
	}

	gameID, err := getActiveGameForPlayer(db.Conn, userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: err.Error(),
		})
		return
	}

	if gameID == "" {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(JSONResponse{
			Status: "ok",
			Data:   map[string]interface{}{"game_id": nil},
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data:   map[string]interface{}{"game_id": gameID},
	})
}

// getActiveGameForPlayer queries the database to find an active (non-finished) game for a player.
// Returns the game ID if found, empty string if no active game exists.
func getActiveGameForPlayer(conn *sql.DB, playerID string) (string, error) {
	// Query database to find active game for player
	rows, err := conn.Query(`
		SELECT game_id FROM game_players 
		WHERE player_id = $1 
		AND game_id IN (SELECT id FROM games WHERE finished = false)
		LIMIT 1
	`, playerID)
	if err != nil {
		return "", fmt.Errorf("error finding player game: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		return "", nil // No active game
	}

	var gameID string
	if err := rows.Scan(&gameID); err != nil {
		return "", fmt.Errorf("error scanning game ID: %w", err)
	}

	return gameID, nil
}
