package lobby

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/util"
)

const (
	// inviteLifetime is how long a link can be used. The host may go away and come back meanwhile: phones
	// close the connection while the link is being sent in another app.
	inviteLifetime = 10 * time.Minute
	// inviteCodeLength gives 60 random bits, 5 in every character.
	inviteCodeLength = 12
)

// CreateInvite sends the player the code for a friend: the one they already have for a game of this kind
// ("" is Durak), even if they have closed it, or a new one if there is none or its time is over.
func (s *Service) CreateInvite(ctx context.Context, playerID, kind string) {
	kind, err := s.engines.Known(kind)
	if err != nil {
		s.conns.SendError(ctx, playerID, err)
		return
	}
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	if err := s.stopSearch(ctx, playerID); err != nil {
		s.conns.SendError(ctx, playerID, err)
		return
	}
	s.closeRematch(ctx, playerID)
	in := s.inviteOf(playerID)
	if in == nil || in.HostID != playerID || in.Kind != kind {
		s.leaveInvite(ctx, playerID)
		if in = s.closedInvite(playerID, kind); in == nil {
			in = &db.Invite{Code: rand.Text()[:inviteCodeLength], HostID: playerID, Kind: kind, ExpiresAt: time.Now().Add(inviteLifetime)}
		}
		if err := s.repo.SaveInvite(ctx, *in); err != nil {
			util.LogErrorContext(ctx, "Error saving an invite", err, "player_id", playerID)
			s.conns.SendError(ctx, playerID, apperr.New(apperr.ServerError, "Could not create the invite; try again"))
			return
		}
		s.closedInvites = slices.DeleteFunc(s.closedInvites, func(other *db.Invite) bool { return other == in })
		s.invites = append(s.invites, in)
		util.LogInfoContext(ctx, "Invite created", "player_id", playerID)
	}
	s.sendInvite(ctx, playerID, in)
	s.scheduleUpdate()
}

// AcceptInvite accepts an invite. The game starts at once if the host is in the lobby, or when they return to it.
func (s *Service) AcceptInvite(ctx context.Context, playerID, code string) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	i := slices.IndexFunc(s.invites, func(in *db.Invite) bool { return in.Code == code && time.Now().Before(in.ExpiresAt) })
	if i < 0 {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.InviteNotFound, "This invite is no longer valid"))
		return
	}
	in := s.invites[i]
	if in.HostID == playerID { // opened their own link
		s.sendInvite(ctx, playerID, in)
		return
	}
	if in.GuestID != "" && in.GuestID != playerID {
		waiting, err := s.inLobby(ctx, in.GuestID)
		if err != nil {
			s.conns.SendError(ctx, playerID, err)
			return
		}
		if waiting {
			s.conns.SendError(ctx, playerID, apperr.New(apperr.InviteTaken, "Somebody else has already accepted this invite"))
			return
		}
	}
	if err := s.stopSearch(ctx, playerID); err != nil {
		s.conns.SendError(ctx, playerID, err)
		return
	}
	s.closeRematch(ctx, playerID)
	if in.GuestID != playerID {
		s.leaveInvite(ctx, playerID)
		s.setGuest(ctx, in, playerID)
	}
	if !s.startInvited(ctx, in) {
		s.sendInvite(ctx, playerID, in)
	}
	s.scheduleUpdate()
}

// CancelInvite closes the invite of its host, who can open it again with CreateInvite. A guest leaves it, and the link works again.
func (s *Service) CancelInvite(ctx context.Context, playerID string) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	s.leaveInvite(ctx, playerID)
}

// resumeInvite continues the invite of a player who has entered the lobby.
func (s *Service) resumeInvite(ctx context.Context, playerID string) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	if in := s.inviteOf(playerID); in != nil && !s.startInvited(ctx, in) {
		s.sendInvite(ctx, playerID, in)
	}
}

// loadInvites is called once, before anybody connects.
func (s *Service) loadInvites(ctx context.Context) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	invites, err := s.repo.ListInvites(ctx)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading the invites", err)
		return
	}
	for _, in := range invites {
		s.invites = append(s.invites, &in)
	}
}

// closeExpiredInvites also tells their players, who may be waiting.
func (s *Service) closeExpiredInvites(ctx context.Context) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	now := time.Now()
	s.closedInvites = slices.DeleteFunc(s.closedInvites, func(in *db.Invite) bool { return !now.Before(in.ExpiresAt) })
	s.invites = slices.DeleteFunc(s.invites, func(in *db.Invite) bool {
		if now.Before(in.ExpiresAt) {
			return false
		}
		for _, id := range []string{in.HostID, in.GuestID} {
			if id != "" {
				s.conns.Send(ctx, id, message.InviteClosed{Type: message.TypeInviteClosed})
			}
		}
		s.deleteInvite(ctx, in)
		return true
	})
}

// The functions below need invitesMutex.

// inviteOf returns the invite that the player has created or accepted, or nil. There is one at most.
func (s *Service) inviteOf(playerID string) *db.Invite {
	for _, in := range s.invites {
		if in.HostID == playerID || in.GuestID == playerID {
			return in
		}
	}
	return nil
}

// closedInvite returns the invite to a game of this kind that the host has closed and can open again, or nil.
func (s *Service) closedInvite(hostID, kind string) *db.Invite {
	for _, in := range s.closedInvites {
		if in.HostID == hostID && in.Kind == kind && time.Now().Before(in.ExpiresAt) {
			return in
		}
	}
	return nil
}

func (s *Service) leaveInvite(ctx context.Context, playerID string) {
	in := s.inviteOf(playerID)
	if in == nil {
		return
	}
	if in.GuestID == playerID {
		s.setGuest(ctx, in, "")
		return
	}
	s.removeInvite(ctx, in)
	if in.GuestID != "" {
		s.conns.Send(ctx, in.GuestID, message.InviteClosed{Type: message.TypeInviteClosed})
		in.GuestID = ""
	}
	s.closedInvites = append(s.closedInvites, in)
}

// setGuest goes on even if the change is not saved: it matters only after a restart.
func (s *Service) setGuest(ctx context.Context, in *db.Invite, playerID string) {
	in.GuestID = playerID
	if err := s.repo.SaveInvite(ctx, *in); err != nil {
		util.LogErrorContext(ctx, "Error saving the guest of an invite", err, "player_id", playerID)
	}
}

func (s *Service) deleteInvite(ctx context.Context, in *db.Invite) {
	if err := s.repo.DeleteInvite(ctx, in.Code); err != nil {
		util.LogErrorContext(ctx, "Error deleting an invite", err, "player_id", in.HostID)
	}
}

func (s *Service) removeInvite(ctx context.Context, in *db.Invite) {
	s.deleteInvite(ctx, in)
	s.invites = slices.DeleteFunc(s.invites, func(other *db.Invite) bool { return other == in })
}

func (s *Service) sendInvite(ctx context.Context, playerID string, in *db.Invite) {
	s.conns.Send(ctx, playerID, message.Invite{Type: message.TypeInvite, Code: in.Code, Host: in.HostID == playerID, Kind: in.Kind})
}

// stopSearch makes sure that the player gets no other opponent. It fails if they are playing already.
func (s *Service) stopSearch(ctx context.Context, playerID string) error {
	s.startGameMutex.Lock() // otherwise a game could start in between
	defer s.startGameMutex.Unlock()
	if err := s.checkNoActiveGame(ctx, playerID); err != nil {
		return err
	}
	if err := s.setWaiting(ctx, playerID, false, ""); err != nil {
		util.LogErrorContext(ctx, "Error stopping the search", err, "player_id", playerID)
		return apperr.New(apperr.ServerError, "Could not stop the search; try again")
	}
	return nil
}

// startInvited starts the game if both players are in the lobby, and reports whether it has done so. Otherwise
// both keep the invite: the matchmaker tries again.
func (s *Service) startInvited(ctx context.Context, in *db.Invite) bool {
	if in.GuestID == "" || !s.startPair(ctx, in.Kind, in.HostID, in.GuestID, false) {
		return false
	}
	s.removeInvite(ctx, in)
	return true
}

// startPair starts a game of two players who have agreed on it, if both are in the lobby.
func (s *Service) startPair(ctx context.Context, kind, playerA, playerB string, rated bool) bool {
	gameID, err := s.createPairGame(kind, playerA, playerB, rated)
	if err != nil {
		util.LogErrorContext(ctx, "Error starting an agreed game", err, "player_a", playerA, "player_b", playerB)
	}
	if gameID == "" {
		return false
	}
	s.tasks.Go(func() { s.games.AnnounceNewGame(s.tasks.Context(), gameID) })
	s.scheduleUpdate()
	return true
}

func (s *Service) createPairGame(kind, playerA, playerB string, rated bool) (string, error) {
	s.startGameMutex.Lock()
	defer s.startGameMutex.Unlock()
	ctx := context.Background() // games are started completely even during shutdown
	for _, id := range []string{playerA, playerB} {
		if waiting, err := s.inLobby(ctx, id); err != nil || !waiting {
			return "", err
		}
	}
	if busy, err := s.anyPlayerHasActiveGame(ctx, playerA, playerB); err != nil || busy {
		return "", err
	}
	return s.startTwoPlayerGame(ctx, kind, playerA, playerB, rated)
}

// inLobby reports whether the player is connected and not playing.
func (s *Service) inLobby(ctx context.Context, playerID string) (bool, error) {
	entries, err := s.repo.LobbyList(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to get lobby list: %w", err)
	}
	for _, e := range entries {
		if e.PlayerID == playerID {
			return true, nil
		}
	}
	return false, nil
}

// retryInvites starts the games that could not be started before because of an error.
func (s *Service) retryInvites(ctx context.Context) {
	s.invitesMutex.Lock()
	defer s.invitesMutex.Unlock()
	for _, in := range slices.Clone(s.invites) {
		s.startInvited(ctx, in)
	}
}
