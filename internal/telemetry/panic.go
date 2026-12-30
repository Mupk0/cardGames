package telemetry

import (
	"context"
	"fmt"
	"runtime/debug"

	"github.com/Mupk0/cardGames/internal/util"
)

// Protect calls fn and returns false if it has panicked. A panic in a goroutine would stop the whole
// server together with all games, so it is logged with its stack and counted instead.
//
// The code after the panic is not executed: release locks with defer. A periodic worker must protect every
// iteration rather than the whole loop, otherwise the server would go on without the worker.
func Protect(ctx context.Context, task string, fn func()) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			Panics.Inc()
			util.LogErrorContext(ctx, "Panic recovered", fmt.Errorf("%v", r), "task", task, "stack", string(debug.Stack()))
			ok = false
		}
	}()
	fn()
	return true
}
