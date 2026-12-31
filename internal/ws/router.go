package ws

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
)

// handleMessage executes a command of a client.
func (s *Server) handleMessage(ctx context.Context, playerID string, command message.Command) {
	ctx, span := telemetry.StartSpan(ctx, "ws "+command.Type())
	defer span.End()
	defer telemetry.ObserveAction(command.Type(), time.Now())

	switch m := command.(type) {
	case message.SetReady:
		// A player joins the lobby not ready; the search starts with this message
		s.lobby.SetReady(ctx, playerID, m.Ready, m.Kind)
	case message.CreateInvite:
		s.lobby.CreateInvite(ctx, playerID, m.Kind)
	case message.AcceptInvite:
		s.lobby.AcceptInvite(ctx, playerID, m.Code)
	case message.CancelInvite:
		s.lobby.CancelInvite(ctx, playerID)
	case message.OfferRematch:
		s.lobby.OfferRematch(ctx, playerID)
	case message.DeclineRematch:
		s.lobby.DeclineRematch(ctx, playerID)
	case message.AcceptBot:
		s.lobby.AcceptBot(ctx, playerID, m.Kind)
	case message.LeaveLobby:
		s.lobby.Leave(ctx, playerID)
	case message.Move:
		s.games.Move(ctx, playerID, m)
	case message.GiveUp:
		s.games.GiveUp(ctx, playerID)
	case message.GetGameState:
		s.games.RequestState(ctx, playerID, m.GameID)
	case message.ListGames:
		if s.registered(ctx, playerID) {
			s.games.ListGames(ctx, playerID)
		}
	case message.WatchGame:
		if s.registered(ctx, playerID) {
			s.games.Watch(ctx, playerID, m.GameID)
		}
	case message.StopWatching:
		s.games.StopWatching(playerID)
	case message.GetActiveGame:
		s.games.SendActiveGame(ctx, playerID)
	case message.GetUserInfo:
		s.sendUserInfo(ctx, playerID)
	default:
		util.LogWarnContext(ctx, "Unknown message type", "player_id", playerID, "message_type", command.Type(), "message", command)
	}
}

// registered tells a guest that this needs an account.
func (s *Server) registered(ctx context.Context, playerID string) bool {
	if err := s.checkRegistered(ctx, playerID); err != nil {
		s.hub.SendError(ctx, playerID, err)
		return false
	}
	return true
}

// sendUserInfo sends the current user's profile.
func (s *Server) sendUserInfo(ctx context.Context, playerID string) {
	user, err := s.accounts.User(ctx, playerID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading the profile", err, "player_id", playerID)
		s.hub.SendError(ctx, playerID, err)
		return
	}

	durak := user.StatsIn(games.Durak)
	info := message.UserInfoData{
		UserID: user.ID, Username: user.Username, Wins: durak.Wins, Losses: durak.Losses, Rating: durak.Rating,
		Ratings: []message.KindRating{}, Guest: user.Guest,
	}
	for _, kind := range slices.Sorted(maps.Keys(user.Ratings)) {
		stats := user.Ratings[kind]
		info.Ratings = append(info.Ratings, message.KindRating{Kind: kind, Rating: stats.Rating, Wins: stats.Wins, Losses: stats.Losses})
	}
	s.hub.Send(ctx, playerID, message.UserInfo{Type: message.TypeUserInfo, Data: info})
}
