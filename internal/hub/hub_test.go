package hub

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Mupk0/cardGames/internal/apperr"
)

// open returns both ends of a WebSocket.
func open(t *testing.T) (server, client *websocket.Conn) {
	t.Helper()
	accepted := make(chan *websocket.Conn, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
		}
		accepted <- c
	}))
	t.Cleanup(s.Close)
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(s.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	server = <-accepted
	t.Cleanup(func() { _, _ = client.Close(), server.Close() })
	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	return server, client
}

func add(t *testing.T, h *Hub, playerID, ip string) (*Conn, *websocket.Conn) {
	t.Helper()
	server, client := open(t)
	c, _ := h.Add(playerID, server, "", 1, ip)
	return c, client
}

func TestPerIPLimit(t *testing.T) {
	h := New(time.Second, 2)
	a, _ := add(t, h, "a", "ip1")
	if !h.Allows("b", "ip1") {
		t.Fatal("the second connection must be allowed")
	}
	add(t, h, "b", "ip1")
	if h.Allows("c", "ip1") {
		t.Error("the third connection exceeds the limit")
	}
	if !h.Allows("c", "ip2") {
		t.Error("addresses must be counted separately")
	}
	if !h.Allows("a", "ip1") {
		t.Error("a reconnecting player replaces their own connection")
	}
	a2, _ := add(t, h, "a", "ip1") // the replaced connection must not be counted any more
	if h.Remove("a", a.ID) {
		t.Error("a late cleanup removed the newer connection")
	}
	if h.Allows("c", "ip1") {
		t.Error("the limit is still reached")
	}
	if !h.Remove("a", a2.ID) || h.Remove("a", a2.ID) {
		t.Error("a connection must be removed exactly once")
	}
	if !h.Allows("c", "ip1") {
		t.Error("the removed connection is still counted")
	}
}

func TestNoLimit(t *testing.T) {
	h := New(time.Second, 0)
	for _, id := range []string{"a", "b", "c"} {
		if !h.Allows(id, "ip") {
			t.Fatal("0 means no limit")
		}
		add(t, h, id, "ip")
	}
}

func TestSend(t *testing.T) {
	ctx := context.Background()
	h := New(time.Second, 0)
	_, a := add(t, h, "a", "ip")
	_, b := add(t, h, "b", "ip")
	h.SendError(ctx, "a", apperr.New(apperr.GameFinished, "only for a"))
	h.Send(ctx, "nobody", "dropped")
	h.Send(ctx, "a", map[string]string{"message": "second"})
	h.Send(ctx, "b", map[string]string{"message": "only for b"})

	read := func(c *websocket.Conn) string {
		t.Helper()
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var m struct{ Message string }
		_ = json.Unmarshal(raw, &m)
		return m.Message
	}
	if first, second := read(a), read(a); first != "only for a" || second != "second" {
		t.Errorf("a received %q and %q", first, second)
	}
	if got := read(b); got != "only for b" {
		t.Errorf("b received %q", got)
	}
}

// The reader of a broken connection must end, because it cleans up.
func TestBrokenConnectionIsClosed(t *testing.T) {
	h := New(time.Second, 0)
	c, client := add(t, h, "a", "ip")
	_ = client.Close()
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
		h.Send(context.Background(), "a", "x")
		select {
		case <-c.done:
			if _, _, err := c.socket.ReadMessage(); err == nil {
				t.Error("the socket is still open")
			}
			return
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the writer goes on")
		}
	}
}

func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestSlowClientDoesNotDelayOthers(t *testing.T) {
	ctx := context.Background()
	h := New(time.Minute, 0)
	slow, _ := add(t, h, "slow", "ip") // never reads
	_, client := add(t, h, "fast", "ip")
	big := strings.Repeat("x", 256<<10)
	// Many megabytes with the race detector: on a busy machine they take longer than the few messages of other tests
	_ = client.SetReadDeadline(time.Now().Add(30 * time.Second))

	start := time.Now()
	for i := 0; ; i++ {
		h.Send(ctx, "slow", big)
		h.Send(ctx, "fast", big)
		if _, _, err := client.ReadMessage(); err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
		if closed(slow.closing) {
			break // disconnected
		}
		if i > 1000 {
			t.Fatal("the slow client is still connected")
		}
	}
	h.Send(ctx, "slow", "dropped")
	if waited := time.Since(start); waited > 20*time.Second {
		t.Errorf("sending waited for the slow client: %v", waited)
	}
	select {
	case <-slow.done:
	case <-time.After(3 * time.Second):
		t.Error("the writer of the slow client goes on")
	}
}

func TestClosingDoesNotWaitForSlowClient(t *testing.T) {
	h := New(time.Minute, 0)
	slow, _ := add(t, h, "slow", "ip")
	for range queueSize { // more than the network buffers hold, but not more than the queue does
		h.Send(context.Background(), "slow", strings.Repeat("x", 1<<20))
	}
	_, client := add(t, h, "fast", "ip")
	h.Send(context.Background(), "fast", "last words")
	start := time.Now()
	h.CloseAll(websocket.CloseServiceRestart, "restart")
	if waited := time.Since(start); waited > closeWait+3*time.Second {
		t.Errorf("closing took %v", waited)
	}
	var got string
	if err := client.ReadJSON(&got); err != nil || got != "last words" {
		t.Errorf("a queued message was lost: %q, %v", got, err)
	}
	if _, _, err := client.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseServiceRestart) {
		t.Errorf("closed with %v", err)
	}
	<-slow.done
}

func TestCloseCodes(t *testing.T) {
	h := New(time.Second, 0)
	a, clientA := add(t, h, "a", "ip")
	_, clientB := add(t, h, "b", "ip")
	a.CloseWithCode(4001, "expired")
	if n := h.CloseAll(websocket.CloseServiceRestart, "restart"); n != 2 {
		t.Errorf("closed %d connections, want 2", n)
	}
	for code, c := range map[int]*websocket.Conn{4001: clientA, websocket.CloseServiceRestart: clientB} {
		_, _, err := c.ReadMessage()
		var closeErr *websocket.CloseError
		if !errors.As(err, &closeErr) || closeErr.Code != code {
			t.Errorf("closed with %v, want %d", err, code)
		}
	}
}

func TestCompressedMessagesArriveUnchanged(t *testing.T) {
	accepted := make(chan *websocket.Conn, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{EnableCompression: true}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
		}
		accepted <- c
	}))
	defer s.Close()
	h := New(time.Second, 0)
	var clients []*websocket.Conn
	for i, compress := range []bool{true, false} { // clients with and without the extension
		c, _, err := (&websocket.Dialer{EnableCompression: compress}).Dial("ws"+strings.TrimPrefix(s.URL, "http"), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		h.Add(string(rune('a'+i)), <-accepted, "", 1, "ip")
		clients = append(clients, c)
	}
	long, short := strings.Repeat("long ", minCompressedSize), "short"
	for _, text := range []string{long, short, long} {
		h.Send(context.Background(), "a", text)
		h.Send(context.Background(), "b", text)
		for _, c := range clients {
			var got string
			if err := c.ReadJSON(&got); err != nil || got != text {
				t.Fatalf("received %d characters, want %d: %v", len(got), len(text), err)
			}
		}
	}
}

func TestOlderLoginDoesNotReplaceNewer(t *testing.T) {
	h := New(time.Second, 0)
	connect := func(session int64) (current, replaced *Conn) {
		server, _ := open(t)
		return h.Add("a", server, "", session, "ip")
	}
	newer, _ := connect(2)
	late, refused := connect(1)
	if late != nil || refused == nil || refused.Session != 1 {
		t.Errorf("the late connection: %+v, %+v", late, refused)
	}
	if h.Get("a") != newer || h.byIP["ip"] != 1 {
		t.Error("the newer connection was replaced")
	}
	if again, replaced := connect(2); again == nil || replaced != newer {
		t.Error("the same login must be able to reconnect")
	}
}
