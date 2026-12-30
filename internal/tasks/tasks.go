// Package tasks tracks connection handlers and background workers, so that shutdown can wait for them.
package tasks

import (
	"context"
	"sync"

	"github.com/Mupk0/cardGames/internal/telemetry"
)

// Group counts running tasks.
type Group struct {
	ctx    context.Context
	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

// NewGroup returns a group whose background workers must stop when ctx is cancelled.
func NewGroup(ctx context.Context) *Group {
	return &Group{ctx: ctx}
}

// Context is cancelled when background workers must stop.
func (g *Group) Context() context.Context { return g.ctx }

// Begin registers a task; it returns false once shutdown has started. Call End when the task is done.
func (g *Group) Begin() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return false
	}
	g.wg.Add(1)
	return true
}

// End marks a task registered with Begin as done.
func (g *Group) End() { g.wg.Done() }

// IsClosed reports whether shutdown has started.
func (g *Group) IsClosed() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.closed
}

// Close rejects new tasks. The returned channel is closed when the running ones are done.
func (g *Group) Close() <-chan struct{} {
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

// Go runs fn in a goroutine that shutdown waits for. A panic ends fn, but not the server; periodic workers
// must also protect every iteration, see telemetry.Protect.
func (g *Group) Go(fn func()) {
	if !g.Begin() {
		return
	}
	go func() {
		defer g.End()
		telemetry.Protect(g.ctx, "background task", fn)
	}()
}
