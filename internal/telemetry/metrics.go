// Package telemetry collects metrics for Prometheus and traces for OpenTelemetry.
package telemetry

import (
	"context"
	"iter"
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

// Operations that save a game.
const (
	SaveMove   = "move"
	SaveFinish = "finish"
	SaveCreate = "create"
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

	// GamesStarted counts games created by the lobby, by kind.
	GamesStarted = factory.NewCounterVec(prometheus.CounterOpts{
		Name: "cardsgo_games_started_total", Help: "Games started, by kind.",
	}, []string{"kind"})
	// GamesFinished counts games whose result is saved, including draws and surrenders, by kind.
	GamesFinished = factory.NewCounterVec(prometheus.CounterOpts{
		Name: "cardsgo_games_finished_total", Help: "Games finished, by kind.",
	}, []string{"kind"})
	// SaveErrors counts games that could not be saved, by operation. An expired turn is tried again every second,
	// so one game can add many errors.
	SaveErrors = factory.NewCounterVec(prometheus.CounterOpts{
		Name: "cardsgo_save_errors_total", Help: "Failed attempts to save a game, by operation.",
	}, []string{"operation"})
	// GuestsCreated counts players who have started without an account.
	GuestsCreated = factory.NewCounter(prometheus.CounterOpts{
		Name: "cardsgo_guests_created_total", Help: "Guests who have started to play without an account.",
	})
	// GuestsRegistered counts guests who have made an account.
	GuestsRegistered = factory.NewCounter(prometheus.CounterOpts{
		Name: "cardsgo_guests_registered_total", Help: "Guests who have registered later.",
	})
	// MailErrors counts letters that could not be sent.
	MailErrors = factory.NewCounter(prometheus.CounterOpts{
		Name: "cardsgo_mail_errors_total", Help: "Letters that could not be sent.",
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
	for _, operation := range []string{SaveMove, SaveFinish, SaveCreate} {
		SaveErrors.WithLabelValues(operation) // otherwise the first error is not an increase
	}
}

// RegisterKinds makes the numbers of games of these kinds zero until the first one, instead of absent.
func RegisterKinds(kinds iter.Seq[string]) {
	for kind := range kinds {
		GamesStarted.WithLabelValues(kind)
		GamesFinished.WithLabelValues(kind)
	}
}

// ObserveAction records how long an action took. action must be a known message type.
func ObserveAction(action string, start time.Time) {
	actionDuration.WithLabelValues(action).Observe(time.Since(start).Seconds())
}

// RegisterGauges adds metrics that are computed when they are requested.
func RegisterGauges(connections func() int, activeGames, overdueGames func(context.Context) (int, error)) {
	factory.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "cardsgo_websocket_connections", Help: "Open WebSocket connections.",
	}, func() float64 { return float64(connections()) })
	registry.MustRegister(
		&gamesCollector{prometheus.NewDesc("cardsgo_games_active", "Unfinished games in the database.", nil, nil), activeGames},
		&gamesCollector{prometheus.NewDesc("cardsgo_games_overdue", "Unfinished games whose turn should have been ended by the server long ago.", nil, nil), overdueGames},
	)
}

// gamesCollector is a number of games in the database.
type gamesCollector struct {
	desc  *prometheus.Desc
	count func(context.Context) (int, error)
}

func (c *gamesCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.desc }

// Collect omits the metric if the database does not answer: the other ones matter most at that time.
func (c *gamesCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if n, err := c.count(ctx); err == nil {
		ch <- prometheus.MustNewConstMetric(c.desc, prometheus.GaugeValue, float64(n))
	}
}

// MetricsHandler serves all metrics in the Prometheus format. Do not make it public.
func MetricsHandler() http.Handler {
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
}
