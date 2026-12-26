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
	case message.TypeSetReady:
		// A player joins the lobby not ready; the search starts with this message
		s.lobby.SetReady(ctx, playerID, m.Bool("ready"))
	case message.TypeCreateInvite:
		s.lobby.CreateInvite(ctx, playerID)
	case message.TypeAcceptInvite:
		s.lobby.AcceptInvite(ctx, playerID, m.String("code"))
	case message.TypeCancelInvite:
		s.lobby.CancelInvite(ctx, playerID)
	case message.TypeOfferRematch:
		s.lobby.OfferRematch(ctx, playerID)
	case message.TypeDeclineRematch:
		s.lobby.DeclineRematch(ctx, playerID)
	case message.TypeLeaveLobby:
		s.lobby.Leave(ctx, playerID)
	case message.TypePlayCard:
		s.games.PlayCard(ctx, playerID, m.String("card"), m.String("attack_card"))
	case message.TypeUnselectCard:
		s.games.UnselectCard(ctx, playerID, m.String("card"))
	case message.TypeEndTurn:
		s.games.EndTurn(ctx, playerID)
	case message.TypePickup:
		s.games.Pickup(ctx, playerID)
	case message.TypeGiveUp:
		s.games.GiveUp(ctx, playerID)
	case message.TypeGetGameState:
		s.games.RequestState(ctx, playerID, m.String("game_id"))
	case message.TypeListGames:
		s.games.ListGames(ctx, playerID)
	case message.TypeWatchGame:
		s.games.Watch(ctx, playerID, m.String("game_id"))
	case message.TypeStopWatching:
		s.games.StopWatching(playerID)
	case message.TypeGetActiveGame:
		s.games.SendActiveGame(ctx, playerID)
	case message.TypeGetUserInfo:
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

	s.hub.Send(ctx, playerID, message.UserInfo{Type: message.TypeUserInfo, Data: message.UserInfoData{
		UserID: user.ID, Username: user.Username, Wins: user.Wins, Losses: user.Losses, Rating: user.Rating,
	}})
}
