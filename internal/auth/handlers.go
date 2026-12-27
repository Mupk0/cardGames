// Package auth provides HTTP handlers for user authentication endpoints.
package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/util"
)

// JSONResponse is a standard JSON response structure for API endpoints.
type JSONResponse struct {
	Status  string      `json:"status"`            // Response status: "ok" or "error"
	Message string      `json:"message,omitempty"` // Error or info message
	Data    interface{} `json:"data,omitempty"`    // Response data payload
}

// Handlers serves the authentication endpoints.
type Handlers struct {
	accounts *Accounts
	jwt      *JWTService
	cookies  CookieOptions
	logins   *loginLimiter
	resets   *passwordResets // nil if the server cannot send letters
	// TestEnvironment tells the web client to show what players do not need. Set it before serving.
	TestEnvironment bool
}

// NewHandlers returns handlers that issue access tokens with jwt.
func NewHandlers(accounts *Accounts, jwt *JWTService, cookies CookieOptions) *Handlers {
	if cookies.SameSite == 0 {
		cookies.SameSite = http.SameSiteStrictMode
	}
	return &Handlers{accounts: accounts, jwt: jwt, cookies: cookies, logins: newLoginLimiter()}
}

// Register handles user registration requests.
//
//	@Summary		Register a new user
//	@Description	Creates an account and returns a JWT. Rate limit: 5 requests/minute per IP.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		RegisterRequest	true	"Registration payload"
//	@Success		201		{object}	AuthSuccessResponse
//	@Failure		400		{object}	apperr.Response
//	@Failure		405		{object}	apperr.Response
//	@Failure		500		{object}	apperr.Response
//	@Router			/api/register [post]
func (h *Handlers) Register(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
		return
	}

	var req struct {
		Username  string `json:"username"`
		Email     string `json:"email"`
		Password  string `json:"password"`
		UseCookie bool   `json:"use_cookie"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "Request body must be JSON with username, email and password"))
		return
	}

	if req.UseCookie && !isJSONRequest(r) {
		apperr.Write(w, http.StatusUnsupportedMediaType, apperr.New(apperr.InvalidRequest, "Content-Type must be application/json"))
		return
	}

	// Create user
	user, err := h.accounts.CreateUser(r.Context(), req.Username, req.Email, req.Password)
	if errors.Is(err, errCreateUser) {
		util.LogErrorContext(r.Context(), "Registration failed because of a server error", err)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "could not create account; please try again"))
		return
	}
	if err != nil {
		apperr.Write(w, http.StatusBadRequest, err)
		return
	}

	ctx := r.Context()
	sid, err := h.accounts.GetAuthSessionID(ctx, user.ID)
	if err != nil {
		util.LogErrorContext(r.Context(), "Error reading auth session after registration", err, "user_id", user.ID)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Failed to issue session"))
		return
	}

	token, err := h.jwt.GenerateToken(user.ID, user.Username, sid)
	if err != nil {
		util.LogErrorContext(r.Context(), "Error generating token during registration", err, "user_id", user.ID, "username", user.Username)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Failed to generate token"))
		return
	}

	refreshRaw, err := h.accounts.CreateRefreshToken(ctx, user.ID)
	if err != nil {
		util.LogErrorContext(r.Context(), "Error creating refresh token during registration", err, "user_id", user.ID)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Failed to issue session"))
		return
	}

	h.logins.remember(user.Username, util.RequestIP(r))
	h.writeSession(w, r, http.StatusCreated, "register", user, token, refreshRaw, req.UseCookie)
}

// Login handles user login requests.
//
//	@Summary		Login
//	@Description	Authenticates with username/password and returns a JWT. Rate limit: 5 requests/minute per IP, and 10 in 15 minutes per username from addresses where the account has not been used.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		LoginRequest	true	"Credentials"
//	@Success		200		{object}	AuthSuccessResponse
//	@Failure		400		{object}	apperr.Response
//	@Failure		401		{object}	apperr.Response
//	@Failure		405		{object}	apperr.Response
//	@Failure		429		{object}	apperr.Response
//	@Failure		500		{object}	apperr.Response
//	@Router			/api/login [post]
func (h *Handlers) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
		return
	}

	var req struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		UseCookie bool   `json:"use_cookie"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "Request body must be JSON with username and password"))
		return
	}

	if req.UseCookie && !isJSONRequest(r) {
		apperr.Write(w, http.StatusUnsupportedMediaType, apperr.New(apperr.InvalidRequest, "Content-Type must be application/json"))
		return
	}

	ip := util.RequestIP(r)
	if !h.logins.allow(req.Username, ip) {
		util.LogWarnContext(r.Context(), "Too many logins to one account", "ip", ip)
		minutes := int(loginWindow / time.Minute)
		apperr.Write(w, http.StatusTooManyRequests, apperr.With(apperr.TooManyLogins, apperr.Params{"minutes": minutes},
			fmt.Sprintf("too many attempts to sign in to this account; try again in %d minutes or set a new password by email", minutes)))
		return
	}

	// Authenticate user
	user, err := h.accounts.AuthenticateUser(r.Context(), req.Username, req.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		// The entered username is not logged: people sometimes type the password there.
		util.LogWarnContext(r.Context(), "Login failed", "ip", ip)
		apperr.Write(w, http.StatusUnauthorized, apperr.New(apperr.InvalidCredentials, "Invalid credentials"))
		return
	}
	if err != nil {
		util.LogErrorContext(r.Context(), "Login failed because of a server error", err)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Could not sign in; please try again"))
		return
	}

	ctx := r.Context()
	sid, refreshRaw, err := h.accounts.StartSession(ctx, user)
	if errors.Is(err, ErrInvalidCredentials) { // the password was changed a moment ago
		apperr.Write(w, http.StatusUnauthorized, apperr.New(apperr.InvalidCredentials, "Invalid credentials"))
		return
	}
	if err != nil {
		util.LogErrorContext(r.Context(), "Error starting a session on login", err, "user_id", user.ID)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Failed to issue session"))
		return
	}
	h.logins.remember(user.Username, ip)

	token, err := h.jwt.GenerateToken(user.ID, user.Username, sid)
	if err != nil {
		util.LogErrorContext(r.Context(), "Error generating token during login", err, "user_id", user.ID, "username", user.Username)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Failed to generate token"))
		return
	}

	h.writeSession(w, r, http.StatusOK, "login", user, token, refreshRaw, req.UseCookie)
}

// Refresh exchanges a refresh token for a new access token and rotated refresh token.
//
//	@Summary		Refresh tokens
//	@Description	Exchanges a refresh token for a new pair of tokens; the old refresh token stops working. Rate limit: 60 requests/minute per IP.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		RefreshRequest	true	"Refresh token"
//	@Success		200		{object}	AuthSuccessResponse
//	@Failure		400		{object}	apperr.Response
//	@Failure		401		{object}	apperr.Response
//	@Failure		405		{object}	apperr.Response
//	@Failure		500		{object}	apperr.Response
//	@Router			/api/refresh [post]
func (h *Handlers) Refresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
		return
	}

	raw, useCookie, ok := readRefreshToken(w, r)
	if !ok {
		return
	}
	if raw == "" {
		apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "refresh_token is required in the JSON body or in the cookie"))
		return
	}

	ctx := r.Context()

	userID, sid, newRefresh, err := h.accounts.RotateRefreshToken(ctx, raw)
	if errors.Is(err, ErrInvalidRefreshToken) {
		// The cookie is not cleared: another tab may have just replaced it with a valid one.
		util.LogWarnContext(ctx, "Refresh refused", "ip", util.RequestIP(r), "reason", err)
		apperr.Write(w, http.StatusUnauthorized, apperr.New(apperr.SessionExpired, "Invalid or expired refresh token"))
		return
	}
	if err != nil {
		util.LogErrorContext(ctx, "Refresh failed because of a server error", err)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Could not renew the session; please try again"))
		return
	}

	user, err := h.accounts.GetUserByID(ctx, userID)
	if err != nil {
		util.LogErrorContext(r.Context(), "Refresh: user lookup failed", err, "user_id", userID)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Failed to load user"))
		return
	}

	access, err := h.jwt.GenerateToken(user.ID, user.Username, sid)
	if err != nil {
		util.LogErrorContext(r.Context(), "Refresh: access token generation failed", err, "user_id", user.ID)
		apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Failed to generate token"))
		return
	}

	h.logins.remember(user.Username, util.RequestIP(r))
	h.writeSession(w, r, http.StatusOK, "refresh", user, access, newRefresh, useCookie)
}

// readRefreshToken takes the token from the JSON body or, if it is not there, from the cookie. The new
// token must be returned the same way, unless the client asks to move it to the cookie. If ok is false,
// the error has already been sent.
func readRefreshToken(w http.ResponseWriter, r *http.Request) (raw string, useCookie, ok bool) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
		UseCookie    bool   `json:"use_cookie"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "Request body must be JSON"))
		return "", false, false
	}
	raw, useCookie = req.RefreshToken, req.UseCookie
	if raw == "" {
		if cookie, err := r.Cookie(refreshCookieName); err == nil {
			raw, useCookie = cookie.Value, true
		}
	}
	if useCookie && !isJSONRequest(r) {
		apperr.Write(w, http.StatusUnsupportedMediaType, apperr.New(apperr.InvalidRequest, "Content-Type must be application/json"))
		return "", false, false
	}
	return raw, useCookie, true
}

// Logout ends the session: the refresh token and all access tokens stop working. It also removes the cookie.
//
//	@Summary		Log out
//	@Description	Ends the session of the refresh token from the JSON body or the cookie: its access tokens stop working too. Removes the cookie. Rate limit: 60 requests/minute per IP, shared with /api/refresh.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		RefreshRequest	false	"Refresh token, if it is not in the cookie"
//	@Success		200		{object}	JSONResponse
//	@Failure		400		{object}	apperr.Response
//	@Failure		405		{object}	apperr.Response
//	@Failure		415		{object}	apperr.Response
//	@Failure		500		{object}	apperr.Response
//	@Router			/api/logout [post]
func (h *Handlers) Logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
		return
	}

	raw, useCookie, ok := readRefreshToken(w, r)
	if !ok {
		return
	}
	if raw != "" {
		userID, err := h.accounts.EndSession(r.Context(), raw)
		if err != nil {
			util.LogErrorContext(r.Context(), "Error ending the session on logout", err)
			apperr.Write(w, http.StatusInternalServerError, apperr.New(apperr.ServerError, "Could not log out; please try again"))
			return
		}
		if userID != "" {
			util.LogInfoContext(r.Context(), "Session ended", "event", "logout", "user_id", userID, "ip", util.RequestIP(r))
		}
	}
	if useCookie {
		h.setRefreshCookie(w, "", -1)
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(JSONResponse{Status: "ok"})
}
