package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// maxDeletedGuests limits one transaction of DeleteLostGuests.
const maxDeletedGuests = 500

// guestName returns a name such as guest-48213. Clients show the number with a word in their language. The number gets
// longer with every attempt, in case most of the short ones are taken.
func guestName(attempt int) (string, error) {
	least := int64(10_000)
	for range attempt {
		least *= 10
	}
	n, err := rand.Int(rand.Reader, big.NewInt(9*least))
	if err != nil {
		return "", fmt.Errorf("guest name: %w", err)
	}
	return fmt.Sprintf("%s%d", util.GuestNamePrefix, least+n.Int64()), nil
}

// CreateGuest creates a user without an email and a password, and their session: without a refresh token
// DeleteLostGuests would remove the user.
func (a *Accounts) CreateGuest(ctx context.Context) (user *User, sid int64, refresh string, err error) {
	user = &User{ID: uuid.NewString(), Guest: true}
	err = a.inTx(ctx, func(ctx context.Context, tx *sql.Tx) error {
		for attempt := range 5 {
			if user.Username, err = guestName(attempt); err != nil {
				return err
			}
			err := tx.QueryRowContext(ctx, `INSERT INTO users (id, username, password_hash, is_guest) VALUES ($1, $2, '', true)
				ON CONFLICT (username) DO NOTHING RETURNING auth_session_id, created_at, updated_at`,
				user.ID, user.Username).Scan(&sid, &user.CreatedAt, &user.UpdatedAt)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			refresh, err = a.insertRefreshToken(ctx, tx, user.ID)
			return err
		}
		return errors.New("all the names are taken")
	})
	if err != nil {
		return nil, 0, "", fmt.Errorf("create guest: %w", err)
	}
	return user, sid, refresh, nil
}

// RegisterGuest turns a guest into a registered user with the same id, session and games. It returns the number of
// the session for a new access token.
func (a *Accounts) RegisterGuest(ctx context.Context, guestID, username, email, password string) (user *User, sid int64, err error) {
	username, email, hash, err := newCredentials(username, email, password)
	if err != nil {
		return nil, 0, err
	}
	queryCtx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	err = a.conn.QueryRowContext(queryCtx, `UPDATE users SET username = $2, email = $3, password_hash = $4, is_guest = false, updated_at = now()
		WHERE id = $1 AND is_guest RETURNING auth_session_id`, guestID, username, email, hash).Scan(&sid)
	a.InvalidateUserCache(guestID)
	a.db.ForgetLobby() // from now on the player is matched with registered ones
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, apperr.New(apperr.AlreadyRegistered, "you already have an account")
	}
	if err != nil {
		return nil, 0, saveUserError(err)
	}
	return &User{ID: guestID, Username: username, Email: &email, PasswordHash: hash}, sid, nil
}

// DeleteLostGuests deletes guests who cannot come back, because their session has ended, and the games in which
// nobody else could be interested. Games with registered players stay. It returns the number of guests.
func (a *Accounts) DeleteLostGuests(ctx context.Context) (deleted int64, err error) {
	err = a.inTx(ctx, func(ctx context.Context, tx *sql.Tx) error {
		// The rows are locked before their tokens are checked again, see changeSession
		var ids []string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(array_agg(id), '{}') FROM (
				SELECT u.id FROM users u
				WHERE u.is_guest AND NOT EXISTS (SELECT 1 FROM refresh_tokens t WHERE t.user_id = u.id)
				LIMIT $1 FOR UPDATE SKIP LOCKED) lost`, maxDeletedGuests).Scan(pq.Array(&ids)); err != nil {
			return fmt.Errorf("find guests: %w", err)
		}
		if len(ids) == 0 {
			return nil
		}
		if err := tx.QueryRowContext(ctx, `WITH deleted AS (
				DELETE FROM users u
				WHERE u.id = ANY($1) AND u.is_guest
					AND NOT EXISTS (SELECT 1 FROM refresh_tokens t WHERE t.user_id = u.id)
					AND NOT EXISTS (SELECT 1 FROM game_players gp INNER JOIN games g ON g.id = gp.game_id AND NOT g.finished
						WHERE gp.player_id = u.id)
				RETURNING id)
			SELECT COALESCE(array_agg(id), '{}') FROM deleted`, pq.Array(ids)).Scan(pq.Array(&ids)); err != nil {
			return fmt.Errorf("delete guests: %w", err)
		}
		// Their opponents have been guests who are gone too, or the bot: nobody has a user any more
		if _, err := tx.ExecContext(ctx, `DELETE FROM games g
			WHERE g.id IN (SELECT game_id FROM game_players WHERE player_id = ANY($1))
				AND NOT EXISTS (SELECT 1 FROM game_players gp INNER JOIN players p ON p.id = gp.player_id
					WHERE gp.game_id = g.id AND p.user_id IS NOT NULL)`, pq.Array(ids)); err != nil {
			return fmt.Errorf("delete games of guests: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM players p
			WHERE p.id = ANY($1) AND NOT EXISTS (SELECT 1 FROM game_players gp WHERE gp.player_id = p.id)`, pq.Array(ids)); err != nil {
			return fmt.Errorf("delete players: %w", err)
		}
		deleted = int64(len(ids))
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("delete lost guests: %w", err)
	}
	return deleted, nil
}

func (a *Accounts) cleanupLostGuests(ctx context.Context) {
	for {
		n, err := a.DeleteLostGuests(ctx)
		if err != nil {
			util.LogWarn("Could not delete guests who cannot come back", "error", err)
			return
		}
		if n > 0 {
			util.LogInfo("Deleted guests who cannot come back", "count", n)
		}
		if n < maxDeletedGuests {
			return
		}
	}
}

// Guest starts a session of a new guest.
//
//	@Summary		Play without an account
//	@Description	Creates a guest and returns a JWT. Guests are matched only with each other, their games are not rated, and they cannot watch games or see the finished ones. A guest whose session has ended is deleted. Rate limit: 10 requests/minute per IP.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		GuestRequest	true	"Where to put the refresh token"
//	@Success		201		{object}	AuthSuccessResponse
//	@Failure		400		{object}	apperr.Response
//	@Failure		405		{object}	apperr.Response
//	@Failure		415		{object}	apperr.Response
//	@Failure		429		{object}	apperr.Response
//	@Failure		500		{object}	apperr.Response
//	@Router			/api/guest [post]
func (h *Handlers) Guest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
		return
	}
	// Also without the cookie: a form on another site must not create guests with the addresses of its visitors
	if !isJSONRequest(r) {
		apperr.Write(w, http.StatusUnsupportedMediaType, apperr.New(apperr.InvalidRequest, "Content-Type must be application/json"))
		return
	}
	var req GuestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "Request body must be JSON"))
		return
	}

	ctx := r.Context()
	user, sid, refresh, err := h.accounts.CreateGuest(ctx)
	if err != nil {
		util.LogErrorContext(ctx, "Could not create a guest", err)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Could not start the game; please try again"))
		return
	}
	token, err := h.jwt.GenerateToken(user.ID, user.Username, sid)
	if err != nil {
		util.LogErrorContext(ctx, "Error generating token for a guest", err, "user_id", user.ID)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Failed to generate token"))
		return
	}
	telemetry.GuestsCreated.Inc()
	h.writeSession(w, r, http.StatusCreated, "guest", user, token, refresh, req.UseCookie)
}

// RegisterGuest returns the handler that makes an account of the guest whom authenticate finds in the request.
//
//	@Summary		Register a guest
//	@Description	Gives the guest a name, an email and a password. The id, the session with its refresh token and the games stay; the access token in the answer has the new name. Requires `Authorization: Bearer <access JWT>`. Rate limit: 5 requests/minute per IP, shared with /api/register and /api/login.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			Authorization	header		string					true	"Bearer <access JWT>"
//	@Param			body			body		RegisterGuestRequest	true	"Registration payload"
//	@Success		200				{object}	AuthSuccessResponse
//	@Failure		400				{object}	apperr.Response
//	@Failure		401				{object}	apperr.Response
//	@Failure		405				{object}	apperr.Response
//	@Failure		429				{object}	apperr.Response
//	@Failure		500				{object}	apperr.Response
//	@Failure		503				{object}	apperr.Response			"The session could not be checked"
//	@Router			/api/guest/register [post]
func (h *Handlers) RegisterGuest(authenticate func(*http.Request) (userID string, err error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.Method != http.MethodPost {
			apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
			return
		}
		guestID, err := authenticate(r)
		if err != nil {
			apperr.WriteAuth(w, err)
			return
		}
		var req RegisterGuestRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "Request body must be JSON with username, email and password"))
			return
		}

		ctx := r.Context()
		user, sid, err := h.accounts.RegisterGuest(ctx, guestID, req.Username, req.Email, req.Password)
		if errors.Is(err, errCreateUser) {
			util.LogErrorContext(ctx, "Registration of a guest failed because of a server error", err, "user_id", guestID)
			apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "could not create account; please try again"))
			return
		}
		if err != nil {
			apperr.Write(w, http.StatusBadRequest, err)
			return
		}
		telemetry.GuestsRegistered.Inc()
		h.logins.remember(user.Username, util.RequestIP(r))
		util.LogInfoContext(ctx, "Guest registered", "event", "register_guest", "user_id", user.ID, "ip", util.RequestIP(r))

		token, err := h.jwt.GenerateToken(user.ID, user.Username, sid)
		if err != nil {
			util.LogErrorContext(ctx, "Error generating token for a registered guest", err, "user_id", user.ID)
			apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Failed to generate token"))
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(JSONResponse{Status: "ok", Data: sessionData(user, token)})
	}
}
