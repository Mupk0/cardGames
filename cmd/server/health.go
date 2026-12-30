package main

import (
	"context"
	"net/http"
	"time"

	"github.com/Mupk0/cardGames/internal/util"
)

// liveHandler answers while the process is able to serve requests. It does not check the database:
// restarting the server would not repair it, but would interrupt all games.
//
//	@Summary		Liveness
//	@Description	Returns 200 with body `ok` while the server is running. Does not check the database.
//	@Tags			health
//	@Produce		plain
//	@Success		200	{string}	string	"ok"
//	@Router			/live [get]
func liveHandler(w http.ResponseWriter, _ *http.Request) {
	writeOK(w)
}

// readyHandler tells whether the server can do its work.
//
//	@Summary		Readiness
//	@Description	Returns 200 with body `ok` if the database is reachable; 503 otherwise. `/health` is the older name.
//	@Tags			health
//	@Produce		plain
//	@Success		200	{string}	string	"ok"
//	@Failure		503	{string}	string	"unhealthy: database connection failed"
//	@Router			/ready [get]
//	@Router			/health [get]
func readyHandler(ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			util.LogWarnContext(ctx, "Not ready: the database does not answer", "error", err)
			http.Error(w, "unhealthy: database connection failed", http.StatusServiceUnavailable)
			return
		}
		writeOK(w)
	}
}

func writeOK(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("ok"))
}
