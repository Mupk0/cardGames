package ws

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/util"
)

// ticketTTL only has to cover the time between requesting a ticket and opening the socket.
const ticketTTL = 30 * time.Second

type ticket struct {
	token     string // access token that the ticket stands for
	expiresAt time.Time
}

// ticketStore holds one-time tickets, which replace access tokens in the WebSocket address: browsers
// cannot set the Authorization header there, and addresses end up in logs. A ticket expires quickly.
type ticketStore struct {
	mu   sync.Mutex
	byID map[string]ticket
}

func newTicketStore() *ticketStore { return &ticketStore{byID: make(map[string]ticket)} }

func (s *ticketStore) issue(token string) string {
	id := rand.Text()
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, t := range s.byID {
		if now.After(t.expiresAt) {
			delete(s.byID, k)
		}
	}
	s.byID[id] = ticket{token: token, expiresAt: now.Add(ticketTTL)}
	return id
}

// redeem returns the access token of a valid ticket and makes the ticket unusable.
func (s *ticketStore) redeem(id string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.byID[id]
	delete(s.byID, id)
	if !ok || time.Now().After(t.expiresAt) {
		return "", false
	}
	return t.token, true
}

func bearerToken(r *http.Request) string {
	token, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !found {
		return ""
	}
	return token
}

// IssueTicket issues a one-time ticket for opening a WebSocket from a browser.
//
//	@Summary		WebSocket ticket
//	@Description	Returns a one-time ticket, valid for 30 seconds, for connecting to /ws?ticket=... Requires `Authorization: Bearer <access JWT>`. Rate limit: 60 requests/minute per IP.
//	@Tags			auth
//	@Produce		json
//	@Param			Authorization	header		string	true	"Bearer <access JWT>"
//	@Success		200				{object}	map[string]interface{}
//	@Failure		401				{object}	map[string]string
//	@Failure		405				{object}	map[string]string
//	@Router			/api/ws-ticket [post]
func (s *Server) IssueTicket(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	fail := func(code int, message string) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "error", "message": message})
	}
	if r.Method != http.MethodPost {
		fail(http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	token := bearerToken(r)
	if _, err := s.authenticateToken(r.Context(), token); err != nil {
		util.LogWarnContext(r.Context(), "WebSocket ticket refused", "error", err)
		fail(http.StatusUnauthorized, "Invalid or expired access token")
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
		"data":   map[string]string{"ticket": s.tickets.issue(token)},
	})
}
