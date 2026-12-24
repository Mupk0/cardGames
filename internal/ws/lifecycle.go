package ws

import (
	"context"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/util"
	"github.com/gorilla/websocket"
)

// appCtx drives background workers (turn timeout, matchmaking, game state cleanup). It is
// cancelled during process shutdown so ticker loops exit cleanly.
var appCtx = context.Background()

// InitAppContext sets the context used for background workers. Call once at
// startup with a cancelable context; cancel it when the process should stop
// background goroutines (e.g. before or with HTTP server shutdown).
func InitAppContext(ctx context.Context) {
	if ctx != nil {
		appCtx = ctx
	}
}

// taskGroup counts connection handlers and background workers, so that shutdown can wait for them.
type taskGroup struct {
	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

var tasks taskGroup

// begin registers a task; it returns false once shutdown has started. Call end when the task is done.
func (g *taskGroup) begin() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return false
	}
	g.wg.Add(1)
	return true
}

func (g *taskGroup) end() { g.wg.Done() }

func (g *taskGroup) isClosed() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.closed
}

// close rejects new tasks. The returned channel is closed when the running ones are done.
func (g *taskGroup) close() <-chan struct{} {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	done := make(chan struct{})
	go func() {
		g.wg.Wait()
		close(done)
	}()
	return done
}

// goBackground runs fn in a goroutine that Shutdown waits for.
func goBackground(fn func()) {
	if !tasks.begin() {
		return
	}
	go func() {
		defer tasks.end()
		fn()
	}()
}

// Shutdown rejects new connections, closes the open ones and waits until the actions in progress are
// saved. Cancel the context given to InitAppContext first: background workers are waited for as well.
// http.Server.Shutdown does none of this, because it does not track WebSocket connections.
func Shutdown(ctx context.Context) error {
	done := tasks.close()

	connections.Lock()
	open := make([]*SafeConnect, 0, len(connections.connections))
	for _, c := range connections.connections {
		open = append(open, c)
	}
	connections.Unlock()

	util.LogInfoContext(ctx, "Closing WebSocket connections", "count", len(open))
	closeMsg := websocket.FormatCloseMessage(websocket.CloseServiceRestart, "Server is restarting")
	for _, c := range open {
		// Both calls are safe to make while another goroutine is writing to the connection.
		_ = c.Conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(time.Second))
		_ = c.Conn.Close()
	}

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
