// Package obs wires structured logging, Prometheus metrics, and optional tracing.
package obs

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

// Metrics holds Cairn Prometheus instruments.
type Metrics struct {
	RequestDuration *prometheus.HistogramVec
	InFlight        prometheus.Gauge
	IngestDuration  prometheus.Histogram
	Abstain         prometheus.Counter
	ProviderErrors  *prometheus.CounterVec
	InvalidCitation prometheus.Counter
	RetrievalHits   prometheus.Histogram
}

// NewMetrics registers instruments on reg. If reg is nil, the default registerer is used.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}
	factory := promauto.With(reg)
	return &Metrics{
		RequestDuration: factory.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "cairn_http_request_duration_seconds",
			Help:    "HTTP request latency.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route", "code"}),
		InFlight: factory.NewGauge(prometheus.GaugeOpts{
			Name: "cairn_http_in_flight",
			Help: "In-flight HTTP requests.",
		}),
		IngestDuration: factory.NewHistogram(prometheus.HistogramOpts{
			Name:    "cairn_ingest_duration_seconds",
			Help:    "Ingest run duration.",
			Buckets: prometheus.DefBuckets,
		}),
		Abstain: factory.NewCounter(prometheus.CounterOpts{
			Name: "cairn_ask_abstain_total",
			Help: "Ask requests that abstained.",
		}),
		ProviderErrors: factory.NewCounterVec(prometheus.CounterOpts{
			Name: "cairn_provider_errors_total",
			Help: "Provider call failures.",
		}, []string{"provider", "op"}),
		InvalidCitation: factory.NewCounter(prometheus.CounterOpts{
			Name: "cairn_invalid_citation_total",
			Help: "Answers whose citation markers failed validation.",
		}),
		RetrievalHits: factory.NewHistogram(prometheus.HistogramOpts{
			Name:    "cairn_retrieval_hits",
			Help:    "Hits returned by retrieval.",
			Buckets: []float64{0, 1, 3, 5, 10, 20},
		}),
	}
}

// Logger returns a slog logger. Server mode uses JSON; CLI uses text.
func Logger(server bool, level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lv}
	if server {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}

// SetupTracing installs an OTLP tracer when endpoint is non-empty.
// The returned shutdown function is always non-nil.
func SetupTracing(ctx context.Context, endpoint string) (func(context.Context) error, error) {
	nop := func(context.Context) error { return nil }
	if endpoint == "" {
		return nop, nil
	}
	exp, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(endpoint))
	if err != nil {
		return nop, err
	}
	res, err := resource.Merge(resource.Default(), resource.NewWithAttributes(
		semconv.SchemaURL,
		semconv.ServiceName("cairn"),
	))
	if err != nil {
		return nop, err
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}
