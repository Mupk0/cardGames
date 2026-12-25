package ws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/hub"
	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/Mupk0/cardsGo/internal/telemetry"
	"github.com/Mupk0/cardsGo/internal/util"
	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"
)

const (
	// CloseCodeTokenExpired is the WebSocket close code for token expiration (4000-4999 range for application-specific codes)
	CloseCodeTokenExpired = 4001
	// CloseCodeRateLimited is sent when the client exceeds the per-connection message rate.
	CloseCodeRateLimited = 4002
	// CloseCodeSessionReplaced is sent when the session has ended: the user logged out or signed in elsewhere.
	CloseCodeSessionReplaced = 4003
)

// closeReason explains to the client why the server ends the connection.
type closeReason struct {
	code int
	text string        // sent with the close code
	err  *apperr.Error // sent before closing, for the user
}

var (
	tokenExpired    = &closeReason{CloseCodeTokenExpired, "Token expired", apperr.New(apperr.SessionExpired, "Your session has expired. Please log in again.")}
	rateLimited     = &closeReason{CloseCodeRateLimited, "Rate limited", apperr.New(apperr.RateLimited, "Message rate limit exceeded. Slow down or reconnect.")}
	sessionReplaced = &closeReason{CloseCodeSessionReplaced, "Session replaced", apperr.New(apperr.SessionReplaced, "This session has ended: you logged out or signed in elsewhere.")}
)

// maxRateStrikes is how many messages in a row may exceed the rate limit before the connection is closed.
const maxRateStrikes = 5

// ServeHTTP authenticates the player (see authenticate), upgrades the request to WebSocket and serves
// the connection until it is closed.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.tasks.Begin() {
		http.Error(w, "Server is shutting down", http.StatusServiceUnavailable)
		return
	}
	defer s.tasks.End()

	ctx := r.Context()
	clientIP := util.RequestIP(r)

	claims, token, err := s.authenticate(r)
	if err != nil {
		telemetry.WebSocketRefused.WithLabelValues(telemetry.RefusedAuth).Inc()
		util.LogWarnContext(ctx, "WebSocket sign-in refused", "ip", clientIP, "error", err)
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	playerID := claims.UserID

	if !s.hub.Allows(playerID, clientIP) {
		telemetry.WebSocketRefused.WithLabelValues(telemetry.RefusedIPLimit).Inc()
		util.LogWarnContext(ctx, "WebSocket per-IP connection limit exceeded", "ip", clientIP, "player_id", playerID)
		http.Error(w, "Too many connections from this address. Try again later.", http.StatusTooManyRequests)
		return
	}

	socket, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		util.LogErrorContext(ctx, "WebSocket upgrade error", err, "player_id", playerID)
		return
	}

	conn, replaced := s.hub.Add(playerID, socket, token, claims.AuthSessionID, clientIP)
	if conn == nil { // a newer login has connected since the check
		s.closeReplaced(ctx, replaced, true)
		return
	}
	defer s.cleanupConnection(playerID, conn.ID)
	if replaced != nil {
		s.closeReplaced(ctx, replaced, replaced.Session != conn.Session)
	}
	util.LogInfoContext(ctx, "WebSocket connected", "player_id", playerID, "ip", clientIP)

	s.cancelPendingDisconnect(playerID)
	s.lobby.SetConnected(ctx, playerID, true)

	_ = socket.SetReadDeadline(time.Now().Add(s.cfg.PongWait))
	socket.SetPongHandler(func(string) error {
		_ = socket.SetReadDeadline(time.Now().Add(s.cfg.PongWait))
		return nil
	})
	socket.SetReadLimit(s.cfg.MaxMessageSize)

	// Send the state before serving messages. new_game is not sent, because the game is not new and
	// game_state is enough for the client to restore it.
	if !s.games.Resume(ctx, playerID) {
		s.lobby.Join(ctx, playerID)
	}
	s.serve(ctx, socket, playerID)
}

// closeReplaced closes a connection that gave way to another one of the player. If it belongs to an older
// login, the client is told so and must not reconnect.
func (s *Server) closeReplaced(ctx context.Context, old *hub.Conn, olderLogin bool) {
	if olderLogin {
		old.SendError(ctx, sessionReplaced.err)
		old.CloseWithCode(sessionReplaced.code, sessionReplaced.text)
		return
	}
	old.Close()
}

// checkAccess returns why the player's connection must be closed, or nil if the access token and the
// session are still valid.
func (s *Server) checkAccess(ctx context.Context, playerID string) *closeReason {
	conn := s.hub.Get(playerID)
	if conn == nil {
		util.LogWarnContext(ctx, "Connection not found for access token check", "player_id", playerID)
		return nil
	}

	claims, err := s.jwt.ValidateToken(conn.Token)
	if err != nil {
		util.LogWarnContext(ctx, "JWT token expired or invalid", "player_id", playerID, "error", err)
		return tokenExpired
	}
	if err := s.accounts.ValidateAccessSession(ctx, claims.UserID, claims.AuthSessionID); err != nil {
		util.LogWarnContext(ctx, "JWT session invalidated", "player_id", playerID, "error", err)
		return sessionReplaced
	}
	return nil
}

// disconnect tells the client the reason and closes the connection.
func (s *Server) disconnect(ctx context.Context, playerID string, reason *closeReason) {
	util.LogInfoContext(ctx, "Disconnecting player", "player_id", playerID, "reason", reason.text)
	conn := s.hub.Get(playerID)
	if conn == nil {
		return
	}
	conn.SendError(ctx, reason.err)
	conn.CloseWithCode(reason.code, reason.text)
	s.cleanupConnection(playerID, conn.ID)
}

// serve reads messages and sends pings until the connection is closed.
func (s *Server) serve(ctx context.Context, socket *websocket.Conn, playerID string) {
	ticker := time.NewTicker(s.cfg.pingPeriod())
	defer ticker.Stop()

	done := make(chan struct{})
	defer func() {
		_ = socket.Close() // unblocks the reader
		<-done             // let it finish the current action: ctx is cancelled when the handler returns
	}()
	go func() {
		defer close(done)
		if !telemetry.Protect(ctx, "websocket messages", func() { s.readMessages(ctx, socket, playerID) }) {
			// The client reconnects and receives the saved state
			_ = socket.WriteControl(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "Internal error"), time.Now().Add(s.cfg.WriteWait))
		}
	}()

	for {
		select {
		case <-ctx.Done():
			util.LogDebugContext(ctx, "Context cancelled, stopping ping ticker", "player_id", playerID)
			return
		case <-done:
			return
		case <-ticker.C:
			if reason := s.checkAccess(ctx, playerID); reason != nil {
				s.disconnect(ctx, playerID, reason)
				return
			}
			conn := s.hub.Get(playerID)
			if conn == nil {
				return
			}
			if err := conn.Ping(); err != nil {
				util.LogErrorContext(ctx, "Error sending ping", err, "player_id", playerID)
				return
			}
		}
	}
}

// readMessage returns the next message. SetReadLimit counts received bytes, so a compressed message is
// also limited after unpacking.
func (s *Server) readMessage(socket *websocket.Conn) ([]byte, error) {
	_, r, err := socket.NextReader()
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r, s.cfg.MaxMessageSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > s.cfg.MaxMessageSize {
		_ = socket.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseMessageTooBig, ""), time.Now().Add(s.cfg.WriteWait))
		return nil, websocket.ErrReadLimit
	}
	return raw, nil
}

// readMessages checks and executes client messages one after another.
func (s *Server) readMessages(ctx context.Context, socket *websocket.Conn, playerID string) {
	var limiter *rate.Limiter
	if s.cfg.MessagesPerSec > 0 {
		limiter = rate.NewLimiter(rate.Limit(s.cfg.MessagesPerSec), s.cfg.messageBurst())
	}
	rateStrikes := 0

	for action := int64(1); ctx.Err() == nil; action++ {
		raw, err := s.readMessage(socket)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				util.LogErrorContext(ctx, "WebSocket read error", err, "player_id", playerID)
			}
			return
		}
		ctx := util.WithAction(ctx, action)

		if limiter != nil && !limiter.Allow() {
			rateStrikes++
			s.hub.SendError(ctx, playerID, apperr.New(apperr.RateLimited, "Too many messages. Slow down."))
			if rateStrikes >= maxRateStrikes {
				s.disconnect(ctx, playerID, rateLimited)
				return
			}
			continue
		}
		rateStrikes = 0

		var m message.Message
		if err := json.Unmarshal(raw, &m); err != nil {
			util.LogErrorContext(ctx, "Error unmarshalling message", err, "player_id", playerID)
			s.hub.SendError(ctx, playerID, apperr.New(apperr.InvalidRequest, "Message must be valid JSON (a single object such as {\"type\":\"play_card\", ...})"))
			continue
		}
		if err := message.Validate(m); err != nil {
			util.LogWarnContext(ctx, "Invalid message received", "player_id", playerID, "error", err, "message", m)
			s.hub.SendError(ctx, playerID, apperr.New(apperr.InvalidRequest, err.Error()))
			continue
		}
		util.LogDebugContext(ctx, "Received message", "player_id", playerID, "message_type", m.Type())

		if reason := s.checkAccess(ctx, playerID); reason != nil {
			s.disconnect(ctx, playerID, reason)
			return
		}
		s.handleMessage(ctx, playerID, m)
	}
}

// cleanupConnection handles the loss of a connection: it immediately removes the player from the lobby
// (stops the search) and gives them time to reconnect before marking them as disconnected. It does
// nothing if the connection has already been cleaned up or replaced by a newer one.
func (s *Server) cleanupConnection(playerID string, connID int64) {
	if !s.hub.Remove(playerID, connID) {
		return
	}
	// During shutdown the lobby is left as is: it is cleared at startup
	if s.tasks.IsClosed() {
		return
	}
	s.lobby.Drop(context.Background(), playerID)
	s.scheduleDisconnect(playerID)
}

// scheduleDisconnect marks the player as disconnected if they do not return within ReconnectGracePeriod.
func (s *Server) scheduleDisconnect(playerID string) {
	timers := &s.pendingDisconnects
	timers.Lock()
	defer timers.Unlock()
	if existing := timers.timers[playerID]; existing != nil {
		existing.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(s.cfg.ReconnectGracePeriod, func() {
		telemetry.Protect(context.Background(), "disconnect after grace period", func() {
			if !s.hub.IsConnected(playerID) {
				s.lobby.SetConnected(context.Background(), playerID, false)
				util.LogInfo("Player disconnect finalized after grace period", "player_id", playerID)
			}
		})
		timers.Lock()
		defer timers.Unlock()
		if timers.timers[playerID] == timer { // it may already belong to a newer disconnect
			delete(timers.timers, playerID)
		}
	})
	timers.timers[playerID] = timer
	util.LogInfo("Player disconnected, grace period started", "player_id", playerID, "grace_period", s.cfg.ReconnectGracePeriod)
}

// cancelPendingDisconnect is called when the player has returned or has left on their own.
func (s *Server) cancelPendingDisconnect(playerID string) {
	s.pendingDisconnects.Lock()
	defer s.pendingDisconnects.Unlock()
	timer := s.pendingDisconnects.timers[playerID]
	if timer != nil {
		timer.Stop()
		delete(s.pendingDisconnects.timers, playerID)
		util.LogDebug("Cancelled pending disconnect timer", "player_id", playerID)
	}
}

// authenticate checks the request by a one-time ticket (?ticket=..., for browsers) or by an access token
// in the Authorization header. Returns the player ID and the access token.
func (s *Server) authenticate(r *http.Request) (claims *auth.Claims, token string, err error) {
	token = bearerToken(r)
	if id := r.URL.Query().Get("ticket"); id != "" {
		var ok bool
		if token, ok = s.tickets.redeem(id); !ok {
			return nil, "", errors.New("the ticket is invalid, expired or already used; request a new one")
		}
	}
	claims, err = s.authenticateToken(r.Context(), token)
	return claims, token, err
}

// Authenticate returns the user whose access token is in the Authorization header of an HTTP request.
func (s *Server) Authenticate(r *http.Request) (userID string, err error) {
	claims, err := s.authenticateToken(r.Context(), bearerToken(r))
	if err != nil {
		return "", err
	}
	return claims.UserID, nil
}

// authenticateToken checks an access token and its session.
func (s *Server) authenticateToken(ctx context.Context, token string) (*auth.Claims, error) {
	if token == "" {
		return nil, errors.New("access token required: use the Authorization header (Bearer ...) or a ticket from POST /api/ws-ticket (?ticket=...)")
	}
	claims, err := s.jwt.ValidateToken(token)
	if err != nil {
		return nil, fmt.Errorf("invalid JWT token: %w", err)
	}
	if err := util.ValidatePlayerID(claims.UserID); err != nil {
		return nil, errors.New("your session has an invalid account id; please sign in again")
	}
	if err := s.accounts.ValidateAccessSession(ctx, claims.UserID, claims.AuthSessionID); err != nil {
		return nil, errors.New("invalid JWT token: session has ended; please sign in again")
	}
	return claims, nil
}
