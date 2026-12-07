package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"
)

var (
	errUpstreamStatus   = errors.New("upstream returned non-200 status")
	errUpstreamTooLarge = errors.New("upstream body exceeds size limit")
)

type document struct {
	contentType string
	body        []byte
	attempts    int
}

type fetcher struct {
	client         *http.Client
	url            string
	attemptTimeout time.Duration
	maxAttempts    int
	backoff        time.Duration
	maxBytes       int64
	metrics        *metrics
	logger         *slog.Logger
}

func newUpstreamClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 512
	transport.MaxIdleConnsPerHost = 256
	transport.IdleConnTimeout = 90 * time.Second
	return &http.Client{Transport: transport}
}

// fetch retrieves a valid document, retrying transport errors, non-200 responses and corrupt bodies with exponential backoff and full jitter until ctx expires.
func (f *fetcher) fetch(ctx context.Context) (document, error) {
	var lastErr error
	for attempt := 1; attempt <= f.maxAttempts; attempt++ {
		if attempt > 1 {
			if err := sleep(ctx, f.jitteredBackoff(attempt)); err != nil {
				return document{}, fmt.Errorf("%w (last attempt: %w)", err, lastErr)
			}
		}

		fetchedDocument, err := f.attempt(ctx)
		f.metrics.upstreamAttempts.WithLabelValues(attemptResult(err)).Inc()
		if err == nil {
			fetchedDocument.attempts = attempt
			return fetchedDocument, nil
		}
		lastErr = err
		f.logger.WarnContext(ctx, "upstream attempt failed",
			"attempt", attempt, "max_attempts", f.maxAttempts, "error", err)

		if ctx.Err() != nil {
			return document{}, fmt.Errorf("%w (last attempt: %w)", ctx.Err(), lastErr)
		}
	}
	return document{}, fmt.Errorf("all %d upstream attempts failed: %w", f.maxAttempts, lastErr)
}

func (f *fetcher) attempt(ctx context.Context) (document, error) {
	ctx, cancel := context.WithTimeout(ctx, f.attemptTimeout)
	defer cancel()

	start := time.Now()
	defer func() { f.metrics.upstreamDuration.Observe(time.Since(start).Seconds()) }()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url, nil)
	if err != nil {
		return document{}, err
	}
	response, err := f.client.Do(request)
	if err != nil {
		return document{}, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return document{}, fmt.Errorf("%w: %d", errUpstreamStatus, response.StatusCode)
	}

	if response.ContentLength > f.maxBytes {
		return document{}, errUpstreamTooLarge
	}
	body, err := readBody(response, f.maxBytes)
	if err != nil {
		return document{}, err
	}
	if int64(len(body)) > f.maxBytes {
		return document{}, errUpstreamTooLarge
	}

	contentType, err := validateDocument(body)
	if err != nil {
		return document{}, err
	}
	return document{contentType: contentType, body: body}, nil
}

func readBody(response *http.Response, maxBytes int64) ([]byte, error) {
	limited := io.LimitReader(response.Body, maxBytes+1)
	if response.ContentLength <= 0 {
		return io.ReadAll(limited)
	}
	buffer := bytes.NewBuffer(make([]byte, 0, int(response.ContentLength)+bytes.MinRead))
	if _, err := buffer.ReadFrom(limited); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func (f *fetcher) jitteredBackoff(attempt int) time.Duration {
	ceiling := f.backoff << (attempt - 2)
	if ceiling <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(ceiling)))
}

func sleep(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func attemptResult(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, errInvalidDocument):
		return "invalid_document"
	case errors.Is(err, errUpstreamStatus):
		return "bad_status"
	case errors.Is(err, errUpstreamTooLarge):
		return "too_large"
	default:
		return "error"
	}
}
