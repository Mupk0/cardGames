// Package hub keeps the open WebSocket connections of players and sends messages to them.
package hub

import (
	"context"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/telemetry"
	"github.com/Mupk0/cardsGo/internal/util"
	"github.com/gorilla/websocket"
)

// Conn is a player's WebSocket connection. Reading needs no locking, because a connection has one reader;
// everything else goes through the methods, which are safe for concurrent use.
type Conn struct {
	ID       int64  // unique per connection, so that a late cleanup does not remove a newer connection
	Token    string // access token the connection was opened with
	ClientIP string // for the per-IP limit
	Session  int64  // grows with every login of the player

	socket    *websocket.Conn
	mu        sync.Mutex // guards message writes; control frames and closing do not need it
	writeWait time.Duration
}

// minCompressedSize is the size from which a message is compressed, if the connection supports it. For
// shorter ones the gain is not worth the processor time.
const minCompressedSize = 512

func (c *Conn) write(b []byte) error {
	return c.locked(len(b), func() error { return c.socket.WriteMessage(websocket.TextMessage, b) })
}

func (c *Conn) locked(size int, send func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.socket.SetWriteDeadline(time.Now().Add(c.writeWait))
	c.socket.EnableWriteCompression(size >= minCompressedSize)
	return send()
}

// SendError sends an error message through this very connection, even if it has already been replaced.
func (c *Conn) SendError(ctx context.Context, err error) {
	b, sendErr := util.MarshalJSON(newErrorMessage(err))
	if sendErr == nil {
		sendErr = c.write(b)
	}
	if sendErr != nil {
		util.LogWarnContext(ctx, "Could not send the error message", "error", sendErr)
	}
}

type errorMessage struct {
	Type    string        `json:"type"`
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Params  apperr.Params `json:"params,omitempty"`
}

func newErrorMessage(err error) errorMessage {
	e := apperr.From(err)
	return errorMessage{Type: "error", Code: e.Code, Message: e.Message, Params: e.Params}
}

// Ping sends a ping frame.
func (c *Conn) Ping() error {
	return c.socket.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(c.writeWait))
}

// Close closes the socket without telling the client the reason. It may be called repeatedly.
func (c *Conn) Close() {
	_ = c.socket.Close()
}

// CloseWithCode tells the client why the connection ends and closes it.
func (c *Conn) CloseWithCode(code int, reason string) {
	_ = c.socket.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(c.writeWait))
	_ = c.socket.Close()
}

// Hub holds at most one connection per player.
type Hub struct {
	writeWait time.Duration
	maxPerIP  int // 0 = unlimited

	// OnBroken is called when writing to a connection fails. Set it before the hub is used.
	OnBroken func(playerID string, connID int64)

	mu     sync.Mutex
	lastID int64
	conns  map[string]*Conn
	byIP   map[string]int
}

// New creates an empty hub. maxPerIP limits simultaneous connections from one address, 0 = unlimited.
func New(writeWait time.Duration, maxPerIP int) *Hub {
	return &Hub{
		writeWait: writeWait,
		maxPerIP:  maxPerIP,
		OnBroken:  func(string, int64) {},
		conns:     make(map[string]*Conn),
		byIP:      make(map[string]int),
	}
}

// Allows checks whether the player may connect from ip. The player's current connection does not count,
// because the new one will replace it.
func (h *Hub) Allows(playerID, ip string) bool {
	if h.maxPerIP <= 0 {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	n := h.byIP[ip]
	if old := h.conns[playerID]; old != nil && old.ClientIP == ip {
		n--
	}
	return n < h.maxPerIP
}

// Add registers a connection and returns it with the one it has replaced, if any. The caller must close
// the replaced connection. If the player already has a connection from a newer login, which may overtake
// this one, the new connection is not registered but returned as replaced, and current is nil.
func (h *Hub) Add(playerID string, socket *websocket.Conn, token string, session int64, ip string) (current, replaced *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lastID++
	added := &Conn{ID: h.lastID, Token: token, Session: session, ClientIP: ip, socket: socket, writeWait: h.writeWait}
	replaced = h.conns[playerID]
	if replaced != nil && replaced.Session > session {
		return nil, added
	}
	if replaced != nil {
		h.releaseIP(replaced.ClientIP)
	}
	h.conns[playerID] = added
	h.byIP[ip]++
	return added, replaced
}

// Remove closes and forgets the player's connection. It does nothing and returns false if the connection
// has already been removed or replaced.
func (h *Hub) Remove(playerID string, connID int64) bool {
	h.mu.Lock()
	c := h.conns[playerID]
	if c == nil || c.ID != connID {
		h.mu.Unlock()
		return false
	}
	delete(h.conns, playerID)
	h.releaseIP(c.ClientIP)
	h.mu.Unlock()
	c.Close()
	return true
}

func (h *Hub) releaseIP(ip string) {
	if h.byIP[ip]--; h.byIP[ip] <= 0 {
		delete(h.byIP, ip)
	}
}

// Get returns the player's connection or nil.
func (h *Hub) Get(playerID string) *Conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[playerID]
}

// Count returns the number of open connections.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

// IsConnected reports whether the player has an open connection.
func (h *Hub) IsConnected(playerID string) bool { return h.Get(playerID) != nil }

func (h *Hub) snapshot() map[string]*Conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	conns := make(map[string]*Conn, len(h.conns))
	for id, c := range h.conns {
		conns[id] = c
	}
	return conns
}

// Send sends msg as JSON to the player if they are connected.
func (h *Hub) Send(ctx context.Context, playerID string, msg any) {
	c := h.Get(playerID)
	if c == nil {
		return
	}
	b, err := util.MarshalJSON(msg)
	if err != nil {
		util.LogErrorContext(ctx, "Error marshaling message", err, "player_id", playerID)
		return
	}
	if err := c.write(b); err != nil {
		util.LogErrorContext(ctx, "Error writing message", err, "player_id", playerID)
		h.OnBroken(playerID, c.ID)
	}
}

// SendError sends an error message to the player.
func (h *Hub) SendError(ctx context.Context, playerID string, err error) {
	h.Send(ctx, playerID, newErrorMessage(err))
}

// Broadcast sends msg as JSON to all connected players.
func (h *Hub) Broadcast(ctx context.Context, msg any) {
	b, err := util.MarshalJSON(msg)
	if err != nil {
		util.LogErrorContext(ctx, "Error marshaling broadcast message", err)
		return
	}
	// Compressed only once for all connections
	prepared, err := websocket.NewPreparedMessage(websocket.TextMessage, b)
	if err != nil {
		util.LogErrorContext(ctx, "Error preparing broadcast message", err)
		return
	}
	for playerID, c := range h.snapshot() {
		if err := c.locked(len(b), func() error { return c.socket.WritePreparedMessage(prepared) }); err != nil {
			util.LogErrorContext(ctx, "Error writing broadcast message", err, "player_id", playerID)
			// OnBroken may broadcast as well, so it must not delay the other players.
			go telemetry.Protect(ctx, "broken connection cleanup", func() { h.OnBroken(playerID, c.ID) })
		}
	}
}

// CloseAll closes all connections with the given code. It does not wait for writes in progress.
func (h *Hub) CloseAll(code int, reason string) int {
	conns := h.snapshot()
	msg := websocket.FormatCloseMessage(code, reason)
	for _, c := range conns {
		_ = c.socket.WriteControl(websocket.CloseMessage, msg, time.Now().Add(time.Second))
		_ = c.socket.Close()
	}
	return len(conns)
}
