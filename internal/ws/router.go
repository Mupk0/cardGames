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

// handleMessage executes a validated client message.
func (s *Server) handleMessage(ctx context.Context, playerID string, m message.Message) {
	// The type is one of the known ones, see message.Validate.
	ctx, span := telemetry.StartSpan(ctx, "ws "+m.Type())
	defer span.End()
	defer telemetry.ObserveAction(m.Type(), time.Now())

	switch m.Type() {
	case message.TypeSetReady:
		// A player joins the lobby not ready; the search starts with this message
		s.lobby.SetReady(ctx, playerID, m.Bool("ready"), m.String("kind"))
	case message.TypeCreateInvite:
		s.lobby.CreateInvite(ctx, playerID, m.String("kind"))
	case message.TypeAcceptInvite:
		s.lobby.AcceptInvite(ctx, playerID, m.String("code"))
	case message.TypeCancelInvite:
		s.lobby.CancelInvite(ctx, playerID)
	case message.TypeOfferRematch:
		s.lobby.OfferRematch(ctx, playerID)
	case message.TypeDeclineRematch:
		s.lobby.DeclineRematch(ctx, playerID)
	case message.TypeAcceptBot:
		s.lobby.AcceptBot(ctx, playerID, m.String("kind"))
	case message.TypeLeaveLobby:
		s.lobby.Leave(ctx, playerID)
	case message.TypePlayCard, message.TypeSelectDefence, message.TypeUnselectCard, message.TypeEndTurn, message.TypePickup,
		message.TypeTakeCard, message.TypeStand, message.TypeUnoPlay, message.TypeUnoDraw, message.TypeUnoPass,
		message.TypePokerFold, message.TypePokerCheck, message.TypePokerCall, message.TypePokerRaise:
		s.games.Move(ctx, playerID, m)
	case message.TypeGiveUp:
		s.games.GiveUp(ctx, playerID)
	case message.TypeGetGameState:
		s.games.RequestState(ctx, playerID, m.String("game_id"))
	case message.TypeListGames:
		if s.registered(ctx, playerID) {
			s.games.ListGames(ctx, playerID)
		}
	case message.TypeWatchGame:
		if s.registered(ctx, playerID) {
			s.games.Watch(ctx, playerID, m.String("game_id"))
		}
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
