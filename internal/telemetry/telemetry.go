package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/Mupk0/cardGames/internal/util"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Setup prepares metrics of HTTP requests and database queries and, if an OTLP endpoint is configured,
// tracing. Call it before opening the database. shutdown sends the remaining spans.
//
// Tracing uses the standard variables: OTEL_EXPORTER_OTLP_ENDPOINT (or ..._TRACES_ENDPOINT) turns it on,
// OTEL_TRACES_SAMPLER, OTEL_SERVICE_NAME and others tune it.
func Setup(ctx context.Context) (shutdown func(context.Context) error, err error) {
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		util.LogWarn("Telemetry error", "error", err)
	}))

	exporter, err := otelprom.New(otelprom.WithRegisterer(registry), otelprom.WithoutScopeInfo(), otelprom.WithoutTargetInfo())
	if err != nil {
		return nil, fmt.Errorf("create metrics exporter: %w", err)
	}
	meters := metric.NewMeterProvider(
		metric.WithReader(exporter),
		// Only the labels that are used. Values chosen by clients, such as the Host header, must never
		// become labels: every new value would take memory forever.
		metric.WithView(metric.NewView(
			metric.Instrument{Name: "http.server.request.duration"},
			metric.Stream{AttributeFilter: attribute.NewAllowKeysFilter("http.route", "http.request.method", "http.response.status_code")},
		)),
	)
	otel.SetMeterProvider(meters)

	if !tracingEnabled() {
		return meters.Shutdown, nil
	}
	spans, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create trace exporter: %w", err)
	}
	res, err := resource.New(ctx,
		resource.WithAttributes(attribute.String("service.name", "cardsgo")),
		resource.WithTelemetrySDK(),
		resource.WithFromEnv(), // may override the name
	)
	if err != nil {
		return nil, fmt.Errorf("describe the service for tracing: %w", err)
	}
	tracers := sdktrace.NewTracerProvider(sdktrace.WithBatcher(spans), sdktrace.WithResource(res))
	otel.SetTracerProvider(tracers)
	util.LogInfo("Tracing enabled")
	return func(ctx context.Context) error {
		return errors.Join(tracers.Shutdown(ctx), meters.Shutdown(ctx))
	}, nil
}

func tracingEnabled() bool {
	if strings.EqualFold(os.Getenv("OTEL_SDK_DISABLED"), "true") || os.Getenv("OTEL_TRACES_EXPORTER") == "none" {
		return false
	}
	return os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" || os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != ""
}

// Middleware measures and traces API requests. It must wrap the ServeMux directly to see the matched
// route. Trace headers of clients are ignored, because anybody can send them. WebSocket connections are
// skipped, because they last for hours: their messages are traced separately (see StartSpan).
func Middleware(mux *http.ServeMux) http.Handler {
	return otelhttp.NewMiddleware("http", otelhttp.WithFilter(func(r *http.Request) bool {
		return strings.HasPrefix(r.URL.Path, "/api/")
	}))(mux)
}

// StartSpan starts a span of the game server, such as one message or one expired turn.
func StartSpan(ctx context.Context, name string) (context.Context, trace.Span) {
	return otel.Tracer("github.com/Mupk0/cardGames").Start(ctx, name)
}
