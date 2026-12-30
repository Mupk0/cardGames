package lobby

import (
	"context"
	"slices"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/util"
)

// rematchTime is how long after a game its players can agree on another one.
const rematchTime = 10 * time.Minute

// rematchAnswerTime is how long the opponent can accept an offer. Then it is refused for them.
const rematchAnswerTime = 15 * time.Second

// maxRematchOffers is how many times a player can offer a rematch after the same game: an opponent who has refused must
// not be asked again and again.
const maxRematchOffers = 3

// rematch is an offer to play once more. Offers are kept in memory only: they end with the connection.
type rematch struct {
	from, to string
	// The same as in the last game
	kind  string
	rated bool
}

func (s *Service) sendRematch(ctx context.Context, playerID, status string) {
	s.conns.Send(ctx, playerID, message.Rematch{Type: message.TypeRematch, Status: status})
}

// OfferRematch offers the last opponent another game, or accepts their offer: then the game starts.
func (s *Service) OfferRematch(ctx context.Context, playerID string) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	if err := s.stopSearch(ctx, playerID); err != nil {
		s.conns.SendError(ctx, playerID, err)
		return
	}
	s.scheduleUpdate()
	s.leaveInvite(ctx, playerID)

	offer := s.rematchOf(playerID)
	if offer != nil && offer.from == playerID {
		s.sendRematch(ctx, playerID, message.RematchStatusOffered)
		return
	}
	if offer != nil {
		s.removeRematch(offer)
		if !s.startPair(ctx, offer.kind, offer.from, offer.to, offer.rated) {
			s.sendRematch(ctx, offer.from, message.RematchStatusClosed)
			s.refuseRematch(ctx, playerID)
		}
		return
	}

	last, err := s.lastGame(ctx, playerID)
	if err != nil {
		util.LogErrorContext(ctx, "Error offering a rematch", err, "player_id", playerID)
		s.conns.SendError(ctx, playerID, apperr.New(apperr.ServerError, "Could not offer a rematch; try again"))
		return
	}
	if last.OpponentID == "" || !s.rematchOffers.Allow(playerID+" "+last.GameID) {
		s.refuseRematch(ctx, playerID)
		return
	}
	offer = &rematch{from: playerID, to: last.OpponentID, kind: last.Kind, rated: last.Rated}
	s.rematches = append(s.rematches, offer)
	s.sendRematch(ctx, playerID, message.RematchStatusOffered)
	s.conns.Send(ctx, last.OpponentID, message.Rematch{Type: message.TypeRematch, Status: message.RematchStatusReceived, Seconds: int(rematchAnswerTime / time.Second)})
	time.AfterFunc(rematchAnswerTime, func() { s.expireRematch(offer) })
}

// expireRematch refuses an offer that has not been accepted in time. The offer may be over already.
func (s *Service) expireRematch(offer *rematch) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	if !slices.Contains(s.rematches, offer) {
		return
	}
	s.removeRematch(offer)
	ctx := s.tasks.Context()
	s.sendRematch(ctx, offer.from, message.RematchStatusClosed)
	s.sendRematch(ctx, offer.to, message.RematchStatusExpired)
}

// DeclineRematch refuses the offer of the opponent or takes the player's own one back.
func (s *Service) DeclineRematch(ctx context.Context, playerID string) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	s.closeRematch(ctx, playerID)
}

func (s *Service) refuseRematch(ctx context.Context, playerID string) {
	s.conns.SendError(ctx, playerID, apperr.New(apperr.RematchUnavailable, "Your opponent cannot play a rematch now"))
}

// lastGame returns an empty value if there is nobody to offer a rematch to: the opponent has left, or either of the
// two has played with somebody else since.
func (s *Service) lastGame(ctx context.Context, playerID string) (db.LastGame, error) {
	since := time.Now().Add(-rematchTime)
	last, err := s.repo.LastGame(ctx, playerID, since)
	if err != nil || last.OpponentID == "" {
		return db.LastGame{}, err
	}
	if back, err := s.repo.LastGame(ctx, last.OpponentID, since); err != nil || back.OpponentID != playerID {
		return db.LastGame{}, err
	}
	if waiting, err := s.inLobby(ctx, last.OpponentID); err != nil || !waiting {
		return db.LastGame{}, err
	}
	return last, nil
}

// The functions below need invitesMutex.

// rematchOf returns the offer that the player has made or received, or nil. There is one at most, because
// both players must be the last opponents of each other.
func (s *Service) rematchOf(playerID string) *rematch {
	for _, r := range s.rematches {
		if r.from == playerID || r.to == playerID {
			return r
		}
	}
	return nil
}

func (s *Service) removeRematch(offer *rematch) {
	s.rematches = slices.DeleteFunc(s.rematches, func(other *rematch) bool { return other == offer })
}

// closeRematch ends the offer of a player who has chosen something else, and tells the opponent.
func (s *Service) closeRematch(ctx context.Context, playerID string) {
	offer := s.rematchOf(playerID)
	if offer == nil {
		return
	}
	s.removeRematch(offer)
	other := offer.from
	if other == playerID {
		other = offer.to
	}
	s.sendRematch(ctx, other, message.RematchStatusClosed)
}

// closeStaleRematches ends the offers whose players have been matched with somebody else.
func (s *Service) closeStaleRematches(ctx context.Context) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	for _, offer := range slices.Clone(s.rematches) {
		for _, id := range []string{offer.from, offer.to} {
			if waiting, err := s.inLobby(ctx, id); err == nil && !waiting {
				s.closeRematch(ctx, id)
				break
			}
		}
	}
}
