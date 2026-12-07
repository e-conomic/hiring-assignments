// -- Main.go : Main endpoint for the document service. Fetches documents from an upstream service. Feches the settings, build the server.go and the upstream.go, start them and wait for shutdown signals. -- //

package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	appConfig, err := loadConfig()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: appConfig.logLevel}))

	if err := run(appConfig, logger); err != nil {
		logger.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

func run(appConfig config, logger *slog.Logger) error {
	serviceMetrics := newMetrics()
	service := &server{
		fetcher: &fetcher{
			client:         newUpstreamClient(),
			url:            appConfig.upstreamURL,
			attemptTimeout: appConfig.attemptTimeout,
			maxAttempts:    appConfig.maxAttempts,
			backoff:        appConfig.backoff,
			maxBytes:       appConfig.maxBodyBytes,
			metrics:        serviceMetrics,
			logger:         logger,
		},
		metrics:        serviceMetrics,
		logger:         logger,
		requestTimeout: appConfig.requestTimeout,
	}
	if appConfig.maxInFlight > 0 {
		service.slots = make(chan struct{}, appConfig.maxInFlight)
	}
	service.ready.Store(true)

	publicServer := &http.Server{
		Addr:              appConfig.listenAddress,
		Handler:           service.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      appConfig.requestTimeout + 5*time.Second,
		IdleTimeout:       60 * time.Second,
	}
	metricsMux := http.NewServeMux()
	metricsMux.Handle("GET /metrics", promhttp.HandlerFor(serviceMetrics.registry, promhttp.HandlerOpts{}))
	// Profiling lives on the internal metrics port, never on the public one.
	metricsMux.HandleFunc("GET /debug/pprof/", pprof.Index)
	metricsMux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
	metricsMux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	metricsMux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	metricsMux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	metricsServer := &http.Server{
		Addr:              appConfig.metricsAddress,
		Handler:           metricsMux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErrors := make(chan error, 2)
	for _, httpServer := range []*http.Server{publicServer, metricsServer} {
		go func() {
			if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serverErrors <- fmt.Errorf("listen on %s: %w", httpServer.Addr, err)
			}
		}()
	}
	logger.Info("document-service started",
		"listen_address", appConfig.listenAddress,
		"metrics_address", appConfig.metricsAddress,
		"upstream_url", appConfig.upstreamURL)

	shutdownSignal, stopListening := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopListening()

	select {
	case err := <-serverErrors:
		return err
	case <-shutdownSignal.Done():
	}

	// Fail readiness first and wait, so Kubernetes stops routing new traffic here
	// before in-flight requests are drained.
	logger.Info("shutdown started",
		"delay", appConfig.shutdownDelay.String(), "grace", appConfig.shutdownGrace.String())
	service.ready.Store(false)
	time.Sleep(appConfig.shutdownDelay)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), appConfig.shutdownGrace)
	defer cancel()
	err := errors.Join(publicServer.Shutdown(shutdownCtx), metricsServer.Shutdown(shutdownCtx))
	logger.Info("shutdown complete")
	return err
}
