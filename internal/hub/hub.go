// Package hub keeps the open WebSocket connections of players and sends messages to them.
package hub

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/telemetry"
	"github.com/Mupk0/cardsGo/internal/util"
	"github.com/gorilla/websocket"
)

// Conn is a player's WebSocket connection. Its methods are safe for concurrent use. Messages are queued and
// sent by a goroutine of the connection, so a slow client delays neither its game nor other players.
type Conn struct {
	ID       int64  // unique per connection, so that a late cleanup does not remove a newer connection
	Token    string // access token the connection was opened with
	LimitKey string // for the per-IP limit, see util.LimitKey
	Session  int64  // grows with every login of the player

	playerID  string
	socket    *websocket.Conn
	writeWait time.Duration

	queue      chan outgoing
	closeOnce  sync.Once
	closeFrame []byte        // sent after the queued messages; set before closing is closed
	closing    chan struct{} // closed when no more messages are accepted
	done       chan struct{} // closed when the writer has finished
}

type outgoing struct {
	size int
	send func(*websocket.Conn) error
}

const (
	// minCompressedSize is the size from which a message is compressed, if the connection supports it. For
	// shorter ones the gain is not worth the processor time.
	minCompressedSize = 512
	// queueSize is how many messages may wait for a client. One that is further behind is disconnected: it
	// gets the current state when it returns.
	queueSize = 64
	// closeWait limits the time to send the queued messages and the reason before closing.
	closeWait = 2 * time.Second
)

var (
	errClosed     = errors.New("the connection is closed")
	errSlowClient = errors.New("the client does not read its messages")
)

func newConn(playerID string, socket *websocket.Conn, writeWait time.Duration) *Conn {
	c := &Conn{
		playerID: playerID, socket: socket, writeWait: writeWait,
		queue: make(chan outgoing, queueSize), closing: make(chan struct{}), done: make(chan struct{}),
	}
	go func() {
		defer close(c.done)
		defer func() { _ = socket.Close() }() // ends the reader, which then cleans up
		telemetry.Protect(context.Background(), "websocket writer", c.writeMessages)
	}()
	return c
}

// writeMessages sends queued messages until the connection is closed or broken.
func (c *Conn) writeMessages() {
	for {
		select {
		case m := <-c.queue:
			if err := c.write(m, c.writeWait); err != nil {
				select {
				case <-c.closing: // closed on purpose
				default:
					util.LogWarn("Error writing message", "error", err, "player_id", c.playerID)
				}
				return
			}
		case <-c.closing:
			c.finish()
			return
		}
	}
}

// finish sends what is left in the queue and then the reason for closing.
func (c *Conn) finish() {
	if c.closeFrame == nil {
		return
	}
	for {
		select {
		case m := <-c.queue:
			if c.write(m, closeWait) != nil {
				return
			}
		default:
			_ = c.socket.WriteControl(websocket.CloseMessage, c.closeFrame, time.Now().Add(closeWait))
			return
		}
	}
}

func (c *Conn) write(m outgoing, wait time.Duration) error {
	_ = c.socket.SetWriteDeadline(time.Now().Add(wait))
	c.socket.EnableWriteCompression(m.size >= minCompressedSize)
	return m.send(c.socket)
}

// enqueue never blocks. A client that has too many messages waiting is disconnected.
func (c *Conn) enqueue(m outgoing) error {
	select {
	case <-c.closing:
		return errClosed
	default:
	}
	select {
	case c.queue <- m:
		return nil
	default:
		telemetry.SlowClients.Inc()
		c.Close()
		return errSlowClient
	}
}

func (c *Conn) sendText(b []byte) error {
	return c.enqueue(outgoing{len(b), func(s *websocket.Conn) error { return s.WriteMessage(websocket.TextMessage, b) }})
}

// SendError sends an error message through this very connection, even if it has already been replaced.
func (c *Conn) SendError(ctx context.Context, err error) {
	b, sendErr := util.MarshalJSON(newErrorMessage(err))
	if sendErr == nil {
		sendErr = c.sendText(b)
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

// Close closes the socket at once, without telling the client the reason. It may be called repeatedly.
func (c *Conn) Close() {
	c.closeOnce.Do(func() { close(c.closing) })
	_ = c.socket.Close()
}

// CloseWithCode sends the queued messages, tells the client why the connection ends and closes it. It waits
// for that, but not longer than closeWait.
func (c *Conn) CloseWithCode(code int, reason string) {
	c.closeOnce.Do(func() {
		c.closeFrame = websocket.FormatCloseMessage(code, reason)
		close(c.closing)
	})
	select {
	case <-c.done:
	case <-time.After(closeWait):
	}
	_ = c.socket.Close()
}

// Hub holds at most one connection per player.
type Hub struct {
	writeWait time.Duration
	maxPerIP  int // 0 = unlimited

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
		conns:     make(map[string]*Conn),
		byIP:      make(map[string]int),
	}
}

// Allows checks whether the player may connect from an address with this util.LimitKey. The player's current connection does not count,
// because the new one will replace it.
func (h *Hub) Allows(playerID, limitKey string) bool {
	if h.maxPerIP <= 0 {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	n := h.byIP[limitKey]
	if old := h.conns[playerID]; old != nil && old.LimitKey == limitKey {
		n--
	}
	return n < h.maxPerIP
}

// Add registers a connection and returns it with the one it has replaced, if any. The caller must close
// the replaced connection. If the player already has a connection from a newer login, which may overtake
// this one, the new connection is not registered but returned as replaced, and current is nil.
func (h *Hub) Add(playerID string, socket *websocket.Conn, token string, session int64, limitKey string) (current, replaced *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lastID++
	added := newConn(playerID, socket, h.writeWait)
	added.ID, added.Token, added.Session, added.LimitKey = h.lastID, token, session, limitKey
	replaced = h.conns[playerID]
	if replaced != nil && replaced.Session > session {
		return nil, added
	}
	if replaced != nil {
		h.releaseIP(replaced.LimitKey)
	}
	h.conns[playerID] = added
	h.byIP[limitKey]++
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
	h.releaseIP(c.LimitKey)
	h.mu.Unlock()
	c.Close()
	return true
}

func (h *Hub) releaseIP(limitKey string) {
	if h.byIP[limitKey]--; h.byIP[limitKey] <= 0 {
		delete(h.byIP, limitKey)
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

// Send queues msg as JSON for the player if they are connected. It does not wait until it is sent.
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
	logDropped(ctx, playerID, c.sendText(b))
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
	m := outgoing{len(b), func(s *websocket.Conn) error { return s.WritePreparedMessage(prepared) }}
	for playerID, c := range h.snapshot() {
		logDropped(ctx, playerID, c.enqueue(m))
	}
}

// logDropped reports a message that was not queued. The connection is closed then, so its reader cleans up.
func logDropped(ctx context.Context, playerID string, err error) {
	switch {
	case errors.Is(err, errSlowClient):
		util.LogWarnContext(ctx, "Client disconnected: too many unread messages", "player_id", playerID)
	case err != nil:
		util.LogDebugContext(ctx, "Message dropped", "player_id", playerID, "reason", err)
	}
}

// CloseAll closes all connections with the given code, see Conn.CloseWithCode.
func (h *Hub) CloseAll(code int, reason string) int {
	conns := h.snapshot()
	var wg sync.WaitGroup
	for _, c := range conns {
		wg.Go(func() { c.CloseWithCode(code, reason) })
	}
	wg.Wait()
	return len(conns)
}
