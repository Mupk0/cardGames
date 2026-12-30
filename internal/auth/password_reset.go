package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/mail"
	"github.com/Mupk0/cardGames/internal/tasks"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
)

const (
	// passwordResetTTL is how long the link from a letter works. The letter names it too.
	passwordResetTTL = time.Hour
	// passwordResetSendTimeout limits the search for the account and the talk with the mail server.
	passwordResetSendTimeout = 30 * time.Second
	// Letters to one address, whoever asks for them.
	passwordResetLetters = 3
	passwordResetWindow  = 15 * time.Minute
)

// ErrInvalidPasswordReset means that the link was used, replaced by a newer one or is too old.
var ErrInvalidPasswordReset = errors.New("invalid password reset token")

// CreatePasswordReset returns the account with the email and a secret that allows setting its password once.
// The previous secret of the account stops working. The error is errUserNotFound if there is no account.
func (a *Accounts) CreatePasswordReset(ctx context.Context, email string) (user *User, raw string, err error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	user, err = scanUserFromRow(a.conn.QueryRowContext(ctx, selectUserFields+` WHERE email = $1`, email))
	if err != nil {
		return nil, "", fmt.Errorf("get user by email: %w", err)
	}
	raw = rand.Text() + rand.Text()
	_, err = a.conn.ExecContext(ctx, `INSERT INTO password_resets (user_id, token_hash, expires_at) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at`,
		user.ID, hashToken(raw), time.Now().UTC().Add(passwordResetTTL))
	if err != nil {
		return nil, "", fmt.Errorf("insert password reset: %w", err)
	}
	return user, raw, nil
}

// ResetPassword sets a new password with a secret from CreatePasswordReset. It ends the session of the user:
// whoever knew the old password must not stay signed in.
func (a *Accounts) ResetPassword(ctx context.Context, raw, password string) (userID string, err error) {
	if err := util.ValidatePassword(password); err != nil {
		return "", err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errResetPassword, err)
	}
	userID, _, err = a.changeSession(ctx, func(ctx context.Context, tx *sql.Tx) (userID string, sid int64, err error) {
		if err := tx.QueryRowContext(ctx, `DELETE FROM password_resets WHERE token_hash = $1 AND expires_at > $2 RETURNING user_id`,
			hashToken(raw), time.Now().UTC()).Scan(&userID); err != nil {
			return "", 0, err
		}
		sid, err = nextSession(ctx, tx, `UPDATE users SET password_hash = $2, auth_session_id = auth_session_id + 1, updated_at = now()
			WHERE id = $1 RETURNING auth_session_id`, userID, hash)
		return userID, sid, err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalidPasswordReset
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", errResetPassword, err)
	}
	return userID, nil
}

// errResetPassword marks a server error in ResetPassword.
var errResetPassword = errors.New("could not reset the password")

func (a *Accounts) cleanupExpiredPasswordResets(ctx context.Context) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	if _, err := a.conn.ExecContext(ctx, `DELETE FROM password_resets WHERE expires_at < $1`, time.Now().UTC()); err != nil {
		util.LogWarn("Could not delete expired password resets", "error", err)
	}
}

// passwordResets sends letters with links for a new password.
type passwordResets struct {
	sender  mail.Sender
	siteURL string
	tasks   *tasks.Group
	limiter *util.RateLimiter
}

// EnablePasswordReset turns on letters with links for a new password. siteURL is the address of the web
// client without a slash at the end; it is not taken from requests, because a forged Host would lead the
// player with the secret to another site. Letters are sent in group. Call it before serving.
func (h *Handlers) EnablePasswordReset(sender mail.Sender, siteURL string, group *tasks.Group) {
	h.resets = &passwordResets{
		sender: sender, siteURL: siteURL, tasks: group,
		limiter: util.NewRateLimiter(passwordResetLetters, passwordResetWindow),
	}
}

// ForgotPassword sends a letter with a link for a new password.
//
//	@Summary		Ask for a link for a new password
//	@Description	Sends a letter with a link to the email of an account. The answer is the same whether or not there is such an account. Rate limit: 5 requests/minute per IP, shared with /api/reset-password.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ForgotPasswordRequest	true	"Email of the account"
//	@Success		200		{object}	JSONResponse
//	@Failure		400		{object}	apperr.Response
//	@Failure		405		{object}	apperr.Response
//	@Failure		503		{object}	apperr.Response
//	@Router			/api/forgot-password [post]
func (h *Handlers) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
		return
	}
	var req ForgotPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "Request body must be JSON with email"))
		return
	}
	email := util.NormalizeEmail(req.Email)
	if err := util.ValidateEmail(email); err != nil {
		apperr.Write(w, http.StatusBadRequest, err)
		return
	}
	if h.resets == nil {
		apperr.Write(w, http.StatusServiceUnavailable, apperr.New(apperr.EmailUnavailable, "This server cannot send letters"))
		return
	}

	// Everything that depends on the account happens after the answer, so that neither the answer nor its
	// time reveals who is registered.
	if h.resets.limiter.Allow(email) {
		ctx, ip := context.WithoutCancel(r.Context()), util.RequestIP(r)
		h.resets.tasks.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, passwordResetSendTimeout)
			defer cancel()
			h.sendPasswordReset(ctx, email, req.Locale, ip)
		})
	} else {
		util.LogWarnContext(r.Context(), "Too many password resets for one email", "ip", util.RequestIP(r))
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(JSONResponse{Status: "ok"})
}

func (h *Handlers) sendPasswordReset(ctx context.Context, email, locale, ip string) {
	user, raw, err := h.accounts.CreatePasswordReset(ctx, email)
	if errors.Is(err, errUserNotFound) {
		util.LogInfoContext(ctx, "Password reset for an unknown email", "ip", ip)
		return
	}
	if err != nil {
		util.LogErrorContext(ctx, "Could not create a password reset", err)
		return
	}
	// The part after # is not sent to servers, so the secret does not get into their logs.
	letter := passwordResetLetter(locale, user.Username, h.resets.siteURL+"/#reset="+raw)
	letter.To = email
	if err := h.resets.sender.Send(ctx, letter); err != nil {
		telemetry.MailErrors.Inc()
		util.LogErrorContext(ctx, "Could not send a password reset", err, "user_id", user.ID)
		return
	}
	util.LogInfoContext(ctx, "Password reset sent", "event", "password_reset_sent", "user_id", user.ID, "ip", ip)
}

// passwordResetLetter returns the letter in Russian or, for any other locale, in English.
func passwordResetLetter(locale, username, link string) mail.Message {
	hours := int(passwordResetTTL / time.Hour)
	if locale == "ru" {
		return mail.Message{
			Subject: "Новый пароль на сайте «Карты на двоих»",
			Body: fmt.Sprintf(`Здравствуйте, %s!

Чтобы задать новый пароль, откройте ссылку:
%s

Она работает %d ч. и только один раз.

Если вы не просили сменить пароль, ничего не делайте: старый продолжит работать.
`, username, link, hours),
		}
	}
	return mail.Message{
		Subject: "New password: Cards for Two",
		Body: fmt.Sprintf(`Hello, %s!

To set a new password, open this link:
%s

It works for %d h and only once.

If you did not ask for a new password, do nothing: the old one still works.
`, username, link, hours),
	}
}

// ResetPassword sets a new password with the secret from the letter.
//
//	@Summary		Set a new password
//	@Description	Sets a new password with the token from the letter and ends the session of the account. The token works once and for an hour. Rate limit: 5 requests/minute per IP, shared with /api/forgot-password.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ResetPasswordRequest	true	"Token and new password"
//	@Success		200		{object}	ResetPasswordResponse
//	@Failure		400		{object}	apperr.Response
//	@Failure		405		{object}	apperr.Response
//	@Failure		500		{object}	apperr.Response
//	@Router			/api/reset-password [post]
func (h *Handlers) ResetPassword(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
		return
	}
	var req ResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "Request body must be JSON with token and password"))
		return
	}

	ctx := r.Context()
	userID, err := h.accounts.ResetPassword(ctx, req.Token, req.Password)
	if errors.Is(err, ErrInvalidPasswordReset) {
		util.LogWarnContext(ctx, "Password reset refused", "ip", util.RequestIP(r))
		apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.ResetLinkInvalid, "The link was already used or is too old; ask for a new one"))
		return
	}
	if errors.Is(err, errResetPassword) {
		util.LogErrorContext(ctx, "Password reset failed because of a server error", err)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Could not change the password; please try again"))
		return
	}
	if err != nil {
		apperr.Write(w, http.StatusBadRequest, err)
		return
	}
	util.LogInfoContext(ctx, "Password changed", "event", "password_reset", "user_id", userID, "ip", util.RequestIP(r))

	// The name is only a convenience: the password has been changed anyway
	var data ResetPasswordData
	if user, err := h.accounts.GetUserByID(ctx, userID); err != nil {
		util.LogErrorContext(ctx, "Password reset: user lookup failed", err, "user_id", userID)
	} else {
		data.Username = user.Username
		// Whoever has the mailbox may sign in now, even if somebody else is guessing the password
		h.logins.remember(user.Username, util.RequestIP(r))
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(JSONResponse{Status: "ok", Data: data})
}
