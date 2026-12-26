package lobby

import (
	"context"
	"slices"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/util"
)

// rematchTime is how long after a game its players can agree on another one.
const rematchTime = 10 * time.Minute

// rematchAnswerTime is how long the opponent can accept an offer. Then it is refused for them.
const rematchAnswerTime = 5 * time.Second

// rematch is an offer to play once more. Offers are kept in memory only: they end with the connection.
type rematch struct {
	from, to string
	rated    bool // the same as the last game
}

// Values of rematchMessage.Status.
const (
	rematchOffered  = "offered"  // the player waits for an answer
	rematchReceived = "received" // the opponent waits for an answer
	rematchClosed   = "closed"   // the opponent has refused, or can no longer play
	rematchExpired  = "expired"  // the player has not accepted the offer in time
)

type rematchMessage struct {
	Type   string `json:"type"`
	Status string `json:"status"`
	// Seconds left to accept the offer, only for rematchReceived
	Seconds int `json:"seconds,omitempty"`
}

func (s *Service) sendRematch(ctx context.Context, playerID, status string) {
	s.conns.Send(ctx, playerID, rematchMessage{Type: "rematch", Status: status})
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
		s.sendRematch(ctx, playerID, rematchOffered)
		return
	}
	if offer != nil {
		s.removeRematch(offer)
		if !s.startPair(ctx, offer.from, offer.to, offer.rated) {
			s.sendRematch(ctx, offer.from, rematchClosed)
			s.refuseRematch(ctx, playerID)
		}
		return
	}

	opponentID, rated, err := s.lastOpponent(ctx, playerID)
	if err != nil {
		util.LogErrorContext(ctx, "Error offering a rematch", err, "player_id", playerID)
		s.conns.SendError(ctx, playerID, apperr.New(apperr.ServerError, "Could not offer a rematch; try again"))
		return
	}
	if opponentID == "" {
		s.refuseRematch(ctx, playerID)
		return
	}
	offer = &rematch{from: playerID, to: opponentID, rated: rated}
	s.rematches = append(s.rematches, offer)
	s.sendRematch(ctx, playerID, rematchOffered)
	s.conns.Send(ctx, opponentID, rematchMessage{Type: "rematch", Status: rematchReceived, Seconds: int(rematchAnswerTime / time.Second)})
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
	s.sendRematch(ctx, offer.from, rematchClosed)
	s.sendRematch(ctx, offer.to, rematchExpired)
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

// lastOpponent returns "" if there is nobody to offer a rematch to: the opponent has left, or either of the
// two has played with somebody else since.
func (s *Service) lastOpponent(ctx context.Context, playerID string) (opponentID string, rated bool, err error) {
	since := time.Now().Add(-rematchTime)
	opponentID, rated, err = s.repo.LastOpponent(ctx, playerID, since)
	if err != nil || opponentID == "" {
		return "", false, err
	}
	if back, _, err := s.repo.LastOpponent(ctx, opponentID, since); err != nil || back != playerID {
		return "", false, err
	}
	if waiting, err := s.inLobby(ctx, opponentID); err != nil || !waiting {
		return "", false, err
	}
	return opponentID, rated, nil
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
	s.sendRematch(ctx, other, rematchClosed)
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
