package main

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

func TestHealthHandlers(t *testing.T) {
	if rec := get(http.HandlerFunc(liveHandler), "/live"); rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Errorf("live: %d %q", rec.Code, rec.Body)
	}
	if rec := get(readyHandler(func(context.Context) error { return nil }), "/ready"); rec.Code != http.StatusOK {
		t.Errorf("ready: %d %q", rec.Code, rec.Body)
	}
	if rec := get(readyHandler(func(context.Context) error { return errors.New("refused") }), "/ready"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("without the database: %d %q", rec.Code, rec.Body)
	}
}

func TestReadyDoesNotWaitForSlowDatabase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		rec := get(readyHandler(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }), "/ready")
		if rec.Code != http.StatusServiceUnavailable || time.Since(start) > 3*time.Second {
			t.Errorf("%d after %s", rec.Code, time.Since(start))
		}
	})
}
