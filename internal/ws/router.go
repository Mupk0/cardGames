package ws

import (
	"context"

	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/util"
)

// handleMessage executes a validated client message.
func (s *Server) handleMessage(ctx context.Context, playerID string, m message.Message) {
	switch m.Type() {
	case "set_ready":
		// A player joins the lobby not ready; the search starts with this message
		s.lobby.SetReady(ctx, playerID, m.Bool("ready"))
	case "leave_lobby":
		s.cancelPendingDisconnect(playerID) // the player has left on their own
		s.lobby.Leave(ctx, playerID)
	case "play_card":
		s.games.PlayCard(ctx, playerID, m.String("card"), m.String("attack_card"))
	case "end_turn":
		s.games.EndTurn(ctx, playerID)
	case "pickup":
		s.games.Pickup(ctx, playerID)
	case "give_up":
		if s.games.GiveUp(ctx, playerID) {
			s.lobby.Broadcast(ctx) // ratings have changed
		}
	case "get_game_state":
		s.games.RequestState(ctx, playerID, m.String("game_id"))
	case "get_active_game":
		s.games.SendActiveGame(ctx, playerID)
	case "get_user_info":
		s.sendUserInfo(ctx, playerID)
	default:
		util.LogWarnContext(ctx, "Unknown message type", "player_id", playerID, "message_type", m.Type(), "message", m)
	}
}

// sendUserInfo sends the current user's profile.
func (s *Server) sendUserInfo(ctx context.Context, playerID string) {
	user, err := s.accounts.User(playerID)
	if err != nil {
		s.hub.SendError(ctx, playerID, "User not found")
		return
	}

	s.hub.Send(ctx, playerID, map[string]any{
		"type": "user_info",
		"data": map[string]any{
			"user_id":  user.ID,
			"username": user.Username,
			"email":    user.Email,
			"wins":     user.Wins,
			"losses":   user.Losses,
			"rating":   user.Rating,
		},
	})
}
