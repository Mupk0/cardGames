// Package ws handles WebSocket message handlers for user-related operations.
package ws

import (
	"context"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
)

// handleGetUserInfo sends the current user's information via WebSocket.
// Uses cached user lookup to reduce database queries.
func handleGetUserInfo(ctx context.Context, playerID string) {
	user, err := auth.GetUserByIDCached(db.GetConn(), playerID)
	if err != nil {
		sendErrorToPlayer(ctx, playerID, "User not found")
		return
	}

		sendToPlayer(ctx, playerID, map[string]interface{}{
		"type": "user_info",
		"data": map[string]interface{}{
			"user_id":  user.ID,
			"username": user.Username,
			"email":    user.Email,
			"wins":     user.Wins,
			"losses":   user.Losses,
			"rating":   user.Rating,
		},
	})
}

