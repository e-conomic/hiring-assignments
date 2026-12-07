package main

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

type metrics struct {
	registry         *prometheus.Registry
	requests         *prometheus.CounterVec
	requestDuration  *prometheus.HistogramVec
	inFlight         prometheus.Gauge
	upstreamAttempts *prometheus.CounterVec
	upstreamDuration prometheus.Histogram
	documentsServed  *prometheus.CounterVec
}

// Buckets cover sub-millisecond upstream hits up to the default request timeout.
var latencyBuckets = []float64{.001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}

func newMetrics() *metrics {
	serviceMetrics := &metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "document_service_http_requests_total",
			Help: "HTTP requests handled, by route pattern and status code.",
		}, []string{"route", "code"}),
		requestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "document_service_http_request_duration_seconds",
			Help:    "End-to-end HTTP request latency, by route pattern.",
			Buckets: latencyBuckets,
		}, []string{"route"}),
		inFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "document_service_http_requests_in_flight",
			Help: "Document requests currently being processed.",
		}),
		upstreamAttempts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "document_service_upstream_attempts_total",
			Help: "Upstream fetch attempts, by result (ok, timeout, error, bad_status, invalid_document, too_large).",
		}, []string{"result"}),
		upstreamDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "document_service_upstream_attempt_duration_seconds",
			Help:    "Latency of a single upstream fetch attempt.",
			Buckets: latencyBuckets,
		}),
		documentsServed: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "document_service_documents_served_total",
			Help: "Documents returned to clients, by content type.",
		}, []string{"content_type"}),
	}
	serviceMetrics.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		serviceMetrics.requests,
		serviceMetrics.requestDuration,
		serviceMetrics.inFlight,
		serviceMetrics.upstreamAttempts,
		serviceMetrics.upstreamDuration,
		serviceMetrics.documentsServed,
	)
	return serviceMetrics
}
