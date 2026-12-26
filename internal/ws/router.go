package ws

import (
	"context"
	"time"

	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/telemetry"
	"github.com/Mupk0/cardsGo/internal/util"
)

// handleMessage executes a validated client message.
func (s *Server) handleMessage(ctx context.Context, playerID string, m message.Message) {
	// The type is one of the known ones, see message.Validate.
	ctx, span := telemetry.StartSpan(ctx, "ws "+m.Type())
	defer span.End()
	defer telemetry.ObserveAction(m.Type(), time.Now())

	switch m.Type() {
	case "set_ready":
		// A player joins the lobby not ready; the search starts with this message
		s.lobby.SetReady(ctx, playerID, m.Bool("ready"))
	case "create_invite":
		s.lobby.CreateInvite(ctx, playerID)
	case "accept_invite":
		s.lobby.AcceptInvite(ctx, playerID, m.String("code"))
	case "cancel_invite":
		s.lobby.CancelInvite(ctx, playerID)
	case "offer_rematch":
		s.lobby.OfferRematch(ctx, playerID)
	case "decline_rematch":
		s.lobby.DeclineRematch(ctx, playerID)
	case "leave_lobby":
		s.lobby.Leave(ctx, playerID)
	case "play_card":
		s.games.PlayCard(ctx, playerID, m.String("card"), m.String("attack_card"))
	case "unselect_card":
		s.games.UnselectCard(ctx, playerID, m.String("card"))
	case "end_turn":
		s.games.EndTurn(ctx, playerID)
	case "pickup":
		s.games.Pickup(ctx, playerID)
	case "give_up":
		s.games.GiveUp(ctx, playerID)
	case "get_game_state":
		s.games.RequestState(ctx, playerID, m.String("game_id"))
	case "list_games":
		s.games.ListGames(ctx, playerID)
	case "watch_game":
		s.games.Watch(ctx, playerID, m.String("game_id"))
	case "stop_watching":
		s.games.StopWatching(playerID)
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
	user, err := s.accounts.User(ctx, playerID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading the profile", err, "player_id", playerID)
		s.hub.SendError(ctx, playerID, err)
		return
	}

	s.hub.Send(ctx, playerID, map[string]any{
		"type": "user_info",
		"data": map[string]any{
			"user_id":  user.ID,
			"username": user.Username,
			"wins":     user.Wins,
			"losses":   user.Losses,
			"rating":   user.Rating,
		},
	})
}
