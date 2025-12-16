package obs

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	GRPCUnaryLatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "grpc_unary_latency_seconds",
			Help:    "Latency of unary gRPC calls.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "code"},
	)

	HTTPReqLatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_latency_seconds",
			Help:    "Latency of HTTP requests.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"path", "method", "status"},
	)

	InFlight = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "inflight_requests",
			Help: "In-flight requests.",
		},
		[]string{"proto"},
	)
)

func Register() {
	prometheus.MustRegister(GRPCUnaryLatency, HTTPReqLatency, InFlight)
}

func MetricsHandler() http.Handler {
	return promhttp.Handler()
}

func ObserveHTTP(start time.Time, path, method, status string) {
	HTTPReqLatency.WithLabelValues(path, method, status).Observe(time.Since(start).Seconds())
}
