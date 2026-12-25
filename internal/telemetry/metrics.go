// Package telemetry collects metrics for Prometheus and traces for OpenTelemetry.
package telemetry

import (
	"context"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Reasons for refusing a WebSocket connection.
const (
	RefusedAuth    = "auth"
	RefusedIPLimit = "ip_limit"
)

// Labels must have few possible values: never use IDs, names or addresses.
var (
	registry = prometheus.NewRegistry()
	factory  = promauto.With(registry)

	actionDuration = factory.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "cardsgo_action_duration_seconds",
		Help:    "Time to handle a player's WebSocket message, by message type. Includes waiting for the previous action of the same game.",
		Buckets: []float64{.001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"action"})

	// GamesStarted counts games created by matchmaking.
	GamesStarted = factory.NewCounter(prometheus.CounterOpts{
		Name: "cardsgo_games_started_total", Help: "Games started.",
	})
	// GamesFinished counts games whose result is saved, including draws and surrenders.
	GamesFinished = factory.NewCounter(prometheus.CounterOpts{
		Name: "cardsgo_games_finished_total", Help: "Games finished.",
	})
	// ClientErrors counts errors reported by the web client, by category.
	ClientErrors = factory.NewCounterVec(prometheus.CounterOpts{
		Name: "cardsgo_client_errors_total", Help: "Errors reported by the web client, by category.",
	}, []string{"category"})
	// Panics counts panics that Protect has recovered from. Each one is a bug: see the log.
	Panics = factory.NewCounter(prometheus.CounterOpts{
		Name: "cardsgo_panics_total", Help: "Recovered panics in WebSocket handlers and background tasks.",
	})
	// SlowClients counts connections closed because the client did not read its messages in time.
	SlowClients = factory.NewCounter(prometheus.CounterOpts{
		Name: "cardsgo_websocket_slow_clients_total", Help: "WebSocket connections closed because of too many unread messages.",
	})
	// WebSocketRefused counts connections refused before the upgrade, by reason.
	WebSocketRefused = factory.NewCounterVec(prometheus.CounterOpts{
		Name: "cardsgo_websocket_refused_total", Help: "WebSocket connections refused, by reason.",
	}, []string{"reason"})
)

func init() {
	registry.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	for _, reason := range []string{RefusedAuth, RefusedIPLimit} {
		WebSocketRefused.WithLabelValues(reason) // report zero instead of nothing
	}
}

// ObserveAction records how long an action took. action must be a known message type.
func ObserveAction(action string, start time.Time) {
	actionDuration.WithLabelValues(action).Observe(time.Since(start).Seconds())
}

// RegisterGauges adds metrics that are computed when they are requested.
func RegisterGauges(connections func() int, activeGames func(context.Context) (int, error)) {
	factory.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "cardsgo_websocket_connections", Help: "Open WebSocket connections.",
	}, func() float64 { return float64(connections()) })
	registry.MustRegister(&activeGamesCollector{count: activeGames})
}

var activeGamesDesc = prometheus.NewDesc("cardsgo_games_active", "Unfinished games in the database.", nil, nil)

type activeGamesCollector struct {
	count func(context.Context) (int, error)
}

func (c *activeGamesCollector) Describe(ch chan<- *prometheus.Desc) { ch <- activeGamesDesc }

// Collect omits the metric if the database does not answer: the other ones matter most at that time.
func (c *activeGamesCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if n, err := c.count(ctx); err == nil {
		ch <- prometheus.MustNewConstMetric(activeGamesDesc, prometheus.GaugeValue, float64(n))
	}
}

// MetricsHandler serves all metrics in the Prometheus format. Do not make it public.
func MetricsHandler() http.Handler {
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
}
