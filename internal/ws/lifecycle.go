package ws

import "context"

// appCtx drives background workers (turn timeout, game state cleanup). It is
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
