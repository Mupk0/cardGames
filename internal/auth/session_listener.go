package auth

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/Mupk0/cardGames/internal/util"
	"github.com/lib/pq"
)

// ListenSessions keeps the cached session ids up to date with logins and logouts handled by other server
// processes, until ctx is cancelled. It uses its own connection to the database and restores it when it
// breaks; meanwhile an ended session is accepted for up to sessionCacheTTL.
func (a *Accounts) ListenSessions(ctx context.Context, dsn string) {
	listener := pq.NewListener(dsn, time.Second, time.Minute, func(event pq.ListenerEventType, err error) {
		switch event {
		case pq.ListenerEventConnected, pq.ListenerEventReconnected:
			util.LogInfo("Listening for session changes")
		default:
			util.LogWarn("Not listening for session changes", "error", err)
		}
	})
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()
	// While there is no connection, Listen waits for it.
	if err := listener.Listen(sessionsChannel); err != nil {
		if ctx.Err() == nil {
			util.LogError("Could not listen for session changes", err)
		}
		return
	}
	for n := range listener.NotificationChannel() {
		if n == nil { // the connection was lost and restored: changes may have been missed
			a.cache.clearSessions()
			continue
		}
		a.applySessionChange(n.Extra)
	}
}

func (a *Accounts) applySessionChange(payload string) {
	userID, id, _ := strings.Cut(payload, " ")
	sid, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		util.LogWarn("Unexpected session notification", "payload", payload)
		return
	}
	a.cache.setSession(userID, sid)
}
