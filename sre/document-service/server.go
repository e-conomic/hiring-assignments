package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"sync/atomic"
	"time"
)

var validIDPattern = regexp.MustCompile(`^[0-9]{1,20}$`)

type server struct {
	fetcher        *fetcher
	metrics        *metrics
	logger         *slog.Logger
	requestTimeout time.Duration
	// slots bounds concurrent document requests; nil means unbounded.
	slots chan struct{}
	ready atomic.Bool
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /{id}", s.serveDocument)
	return s.instrument(mux)
}

// /healthz returns 200 OK if the service is running, regardless of whether it is ready to serve requests.
func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// /readyz returns 200 OK if the service is ready to serve requests, or 503 if it is shutting down.
func (s *server) readyz(w http.ResponseWriter, _ *http.Request) {
	if !s.ready.Load() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "shutting down"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// /{id} returns a document fetched from the upstream service, or an error if the upstream service fails to respond or returns an invalid document.
func (s *server) serveDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validIDPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return
	}

	if s.slots != nil {
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		default:
			// Shed load instead of queueing until every request times out.
			w.Header().Set("Retry-After", "1")
			writeError(w, http.StatusServiceUnavailable, "server is at capacity")
			s.logger.WarnContext(r.Context(), "request shed", "id", id)
			return
		}
	}
	s.metrics.inFlight.Inc()
	defer s.metrics.inFlight.Dec()

	ctx, cancel := context.WithTimeout(r.Context(), s.requestTimeout)
	defer cancel()

	start := time.Now()
	fetchedDocument, err := s.fetcher.fetch(ctx)
	if err != nil {
		status, message := classifyFetchError(r.Context(), err)
		s.logger.ErrorContext(ctx, "document request failed",
			"id", id, "status", status, "duration_ms", time.Since(start).Milliseconds(), "error", err)
		if status != 0 {
			writeError(w, status, message)
		}
		return
	}

	headers := w.Header()
	headers.Set("Content-Type", fetchedDocument.contentType)
	headers.Set("Content-Length", strconv.Itoa(len(fetchedDocument.body)))
	headers.Set("Cache-Control", "no-store")
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("X-Upstream-Attempts", strconv.Itoa(fetchedDocument.attempts))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(fetchedDocument.body); err != nil {
		s.logger.WarnContext(ctx, "writing response failed", "id", id, "error", err)
		return
	}

	s.metrics.documentsServed.WithLabelValues(fetchedDocument.contentType).Inc()
	s.logger.DebugContext(ctx, "document served",
		"id", id,
		"content_type", fetchedDocument.contentType,
		"bytes", len(fetchedDocument.body),
		"attempts", fetchedDocument.attempts,
		"duration_ms", time.Since(start).Milliseconds())
}

// classifyFetchError maps a fetch failure to a client response.
func classifyFetchError(clientCtx context.Context, err error) (int, string) {
	switch {
	case clientCtx.Err() != nil:
		return 0, ""
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "upstream did not respond in time"
	default:
		return http.StatusBadGateway, "upstream did not return a valid document"
	}
}

// instrument records request count and latency per route pattern.
func (s *server) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)

		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		s.metrics.requests.WithLabelValues(route, strconv.Itoa(recorder.status)).Inc()
		s.metrics.requestDuration.WithLabelValues(route).Observe(time.Since(start).Seconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (recorder *statusRecorder) WriteHeader(status int) {
	recorder.status = status
	recorder.ResponseWriter.WriteHeader(status)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
