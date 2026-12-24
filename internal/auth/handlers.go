// Package auth provides HTTP handlers for user authentication endpoints.
package auth

import (
	"encoding/json"
	"net/http"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/util"
)

// JSONResponse is a standard JSON response structure for API endpoints.
type JSONResponse struct {
	Status  string      `json:"status"`            // Response status: "ok" or "error"
	Message string      `json:"message,omitempty"` // Error or info message
	Data    interface{} `json:"data,omitempty"`    // Response data payload
}

// RegisterHandler handles user registration requests.
//
//	@Summary		Register a new user
//	@Description	Creates an account and returns a JWT. Rate limit: 5 requests/minute per IP.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		RegisterRequest	true	"Registration payload"
//	@Success		201		{object}	AuthSuccessResponse
//	@Failure		400		{object}	ErrorResponse
//	@Failure		405		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Router			/api/register [post]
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
			Message: "Request body must be JSON with username, password, and optional email",
		})
		return
	}

	// Create user
	user, err := CreateUser(req.Username, req.Email, req.Password)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: err.Error(),
		})
		return
	}

	ctx := r.Context()
	sid, err := GetAuthSessionID(ctx, db.Conn, user.ID)
	if err != nil {
		util.LogError("Error reading auth session after registration", err, "user_id", user.ID)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to issue session",
		})
		return
	}

	token, err := GenerateToken(user.ID, user.Username, sid)
	if err != nil {
		util.LogError("Error generating token during registration", err, "user_id", user.ID, "username", user.Username)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to generate token",
		})
		return
	}

	refreshRaw, err := CreateRefreshToken(ctx, db.Conn, user.ID)
	if err != nil {
		util.LogError("Error creating refresh token during registration", err, "user_id", user.ID)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to issue session",
		})
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data: map[string]interface{}{
			"token":         token,
			"refresh_token": refreshRaw,
			"user_id":       user.ID,
			"username":      user.Username,
		},
	})
}

// LoginHandler handles user login requests.
//
//	@Summary		Login
//	@Description	Authenticates with username/password and returns a JWT. Rate limit: 5 requests/minute per IP.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		LoginRequest	true	"Credentials"
//	@Success		200		{object}	AuthSuccessResponse
//	@Failure		400		{object}	ErrorResponse
//	@Failure		401		{object}	ErrorResponse
//	@Failure		405		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Router			/api/login [post]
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
			Message: "Request body must be JSON with username and password",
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

	ctx := r.Context()
	if err := RevokeAllRefreshTokensForUser(ctx, db.Conn, user.ID); err != nil {
		util.LogError("Error revoking refresh tokens on login", err, "user_id", user.ID)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to issue session",
		})
		return
	}

	sid, err := BumpAuthSessionID(ctx, db.Conn, user.ID)
	if err != nil {
		util.LogError("Error bumping auth session on login", err, "user_id", user.ID)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to issue session",
		})
		return
	}

	token, err := GenerateToken(user.ID, user.Username, sid)
	if err != nil {
		util.LogError("Error generating token during login", err, "user_id", user.ID, "username", user.Username)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to generate token",
		})
		return
	}

	refreshRaw, err := CreateRefreshToken(ctx, db.Conn, user.ID)
	if err != nil {
		util.LogError("Error creating refresh token during login", err, "user_id", user.ID)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to issue session",
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(JSONResponse{
		Status: "ok",
		Data: map[string]interface{}{
			"token":         token,
			"refresh_token": refreshRaw,
			"user_id":       user.ID,
			"username":      user.Username,
		},
	})
}

// RefreshHandler exchanges a refresh token for a new access token and rotated refresh token.
//
//	@Summary		Refresh tokens
//	@Description	Exchanges a refresh token for a new pair of tokens; the old refresh token stops working. Rate limit: 30 requests/minute per IP.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		RefreshRequest	true	"Refresh token"
//	@Success		200		{object}	AuthSuccessResponse
//	@Failure		400		{object}	ErrorResponse
//	@Failure		401		{object}	ErrorResponse
//	@Failure		405		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Router			/api/refresh [post]
func RefreshHandler(w http.ResponseWriter, r *http.Request) {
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
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RefreshToken == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "JSON body with refresh_token is required",
		})
		return
	}

	ctx := r.Context()

	userID, newRefresh, err := RotateRefreshToken(ctx, db.Conn, req.RefreshToken)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Invalid or expired refresh token",
		})
		return
	}

	user, err := GetUserByID(db.Conn, userID)
	if err != nil {
		util.LogError("Refresh: user lookup failed", err, "user_id", userID)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to load user",
		})
		return
	}

	sid, err := GetAuthSessionID(ctx, db.Conn, user.ID)
	if err != nil {
		util.LogError("Refresh: auth session lookup failed", err, "user_id", user.ID)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(JSONResponse{
			Status:  "error",
			Message: "Failed to generate token",
		})
		return
	}

	access, err := GenerateToken(user.ID, user.Username, sid)
	if err != nil {
		util.LogError("Refresh: access token generation failed", err, "user_id", user.ID)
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
			"token":         access,
			"refresh_token": newRefresh,
			"user_id":       user.ID,
			"username":      user.Username,
		},
	})
}
