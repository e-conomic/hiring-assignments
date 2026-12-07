package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"
)

// Settings for the service
type config struct {
	listenAddress  string
	metricsAddress string
	upstreamURL    string
	requestTimeout time.Duration
	attemptTimeout time.Duration
	maxAttempts    int
	backoff        time.Duration
	maxBodyBytes   int64
	maxInFlight    int
	shutdownDelay  time.Duration
	shutdownGrace  time.Duration
	logLevel       slog.Level
}

// Reads and validates settings.
func loadConfig() (config, error) {
	var configErrors []error
	appConfig := config{
		listenAddress:  envString("LISTEN_ADDR", ":8080"),
		metricsAddress: envString("METRICS_ADDR", ":9090"),
		upstreamURL:    envString("UPSTREAM_URL", "http://localhost:3000/"),
		requestTimeout: envDuration("REQUEST_TIMEOUT", 5*time.Second, &configErrors),
		attemptTimeout: envDuration("UPSTREAM_ATTEMPT_TIMEOUT", 2*time.Second, &configErrors),
		maxAttempts:    envInt("UPSTREAM_MAX_ATTEMPTS", 3, &configErrors),
		backoff:        envDuration("UPSTREAM_BACKOFF", 50*time.Millisecond, &configErrors),
		maxBodyBytes:   int64(envInt("MAX_BODY_BYTES", 10<<20, &configErrors)),
		maxInFlight:    envInt("MAX_IN_FLIGHT", 200, &configErrors),
		shutdownDelay:  envDuration("SHUTDOWN_DELAY", 0, &configErrors),
		shutdownGrace:  envDuration("SHUTDOWN_GRACE", 15*time.Second, &configErrors),
	}
	if err := appConfig.logLevel.UnmarshalText([]byte(envString("LOG_LEVEL", "info"))); err != nil {
		configErrors = append(configErrors, fmt.Errorf("LOG_LEVEL: %w", err))
	}
	if appConfig.maxAttempts < 1 {
		configErrors = append(configErrors, errors.New("UPSTREAM_MAX_ATTEMPTS must be at least 1"))
	}
	if appConfig.maxInFlight < 0 {
		configErrors = append(configErrors, errors.New("MAX_IN_FLIGHT must be 0 (unbounded) or positive"))
	}
	return appConfig, errors.Join(configErrors...) // returns nil if no errors. This appends all the errors into a single error.
}

func envString(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func envDuration(key string, fallback time.Duration, configErrors *[]error) time.Duration {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		*configErrors = append(*configErrors, fmt.Errorf("%s: %w", key, err))
		return fallback
	}
	return duration
}

func envInt(key string, fallback int, configErrors *[]error) int {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}
	number, err := strconv.Atoi(value)
	if err != nil {
		*configErrors = append(*configErrors, fmt.Errorf("%s: %w", key, err))
		return fallback
	}
	return number
}
