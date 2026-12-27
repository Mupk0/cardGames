package telemetry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace"
)

func scrape(t *testing.T) string {
	t.Helper()
	rec := httptest.NewRecorder()
	MetricsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics: %d %s", rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func TestTelemetry(t *testing.T) {
	received := make(chan string, 10)
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- r.URL.Path + " " + string(body)
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")

	shutdown, err := Setup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var dbErr error
	RegisterGauges(func() int { return 3 }, func(context.Context) (int, error) { return 2, dbErr }, func(context.Context) (int, error) { return 1, dbErr })
	ObserveAction("play_card", time.Now())

	var seen trace.SpanContext
	mux := http.NewServeMux()
	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		seen = trace.SpanContextFromContext(r.Context())
		w.WriteHeader(http.StatusUnauthorized)
	})
	mux.HandleFunc("/ws", func(_ http.ResponseWriter, r *http.Request) {
		if trace.SpanContextFromContext(r.Context()).IsValid() {
			t.Error("a WebSocket connection must not be one long span")
		}
	})
	h := Middleware(mux)
	const clientTrace = "11111111111111111111111111111111"
	for _, path := range []string{"/api/login", "/ws"} {
		r := httptest.NewRequest(http.MethodPost, "http://attacker-chosen-host"+path, nil)
		r.Header.Set("traceparent", "00-"+clientTrace+"-2222222222222222-01")
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	if !seen.IsValid() || seen.TraceID().String() == clientTrace {
		t.Errorf("trace of the request: %v", seen)
	}

	metrics := scrape(t)
	for _, want := range []string{
		`http_server_request_duration_seconds_count{http_request_method="POST",http_response_status_code="401",http_route="/api/login"} 1`,
		`cardsgo_action_duration_seconds_count{action="play_card"} 1`,
		"cardsgo_websocket_connections 3",
		"cardsgo_games_active 2",
		"cardsgo_games_overdue 1",
		`cardsgo_save_errors_total{operation="move"} 0`,
		`cardsgo_save_errors_total{operation="finish"} 0`,
		`cardsgo_save_errors_total{operation="create"} 0`,
		"cardsgo_mail_errors_total 0",
		`cardsgo_websocket_refused_total{reason="auth"} 0`,
	} {
		if !strings.Contains(metrics, want) {
			t.Errorf("no %s in the metrics", want)
		}
	}
	if strings.Contains(metrics, "attacker-chosen-host") {
		t.Error("the Host header is in the metrics")
	}

	dbErr = errors.New("database is down")
	if metrics = scrape(t); strings.Contains(metrics, "cardsgo_games_active") || strings.Contains(metrics, "cardsgo_games_overdue") || !strings.Contains(metrics, "cardsgo_websocket_connections 3") {
		t.Error("without the database only the numbers of games must be missing")
	}

	if err := shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-received:
		if !strings.HasPrefix(got, "/v1/traces ") || !strings.Contains(got, "/api/login") || !strings.Contains(got, "cardsgo") {
			t.Errorf("exported %q", got)
		}
	default:
		t.Error("shutdown has not sent the spans")
	}
}

func TestTracingEnabled(t *testing.T) {
	for _, name := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_SDK_DISABLED", "OTEL_TRACES_EXPORTER"} {
		t.Setenv(name, "")
	}
	if tracingEnabled() {
		t.Error("tracing must be off by default")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "http://localhost:4318/v1/traces")
	if !tracingEnabled() {
		t.Error("an endpoint must turn tracing on")
	}
	t.Setenv("OTEL_SDK_DISABLED", "true")
	if tracingEnabled() {
		t.Error("OTEL_SDK_DISABLED must turn tracing off")
	}
}
