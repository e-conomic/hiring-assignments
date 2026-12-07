package main

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type testOptions struct {
	attemptTimeout time.Duration
	requestTimeout time.Duration
	maxInFlight    int
}

// newTestService starts a fake upstream with the given handler and returns the service
// pointed at it.
func newTestService(t *testing.T, options testOptions, upstreamHandler http.HandlerFunc) (*server, *httptest.Server) {
	t.Helper()
	if options.attemptTimeout == 0 {
		options.attemptTimeout = time.Second
	}
	if options.requestTimeout == 0 {
		options.requestTimeout = 3 * time.Second
	}
	upstreamServer := httptest.NewServer(upstreamHandler)
	t.Cleanup(upstreamServer.Close)

	testMetrics := newMetrics()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := &server{
		fetcher: &fetcher{
			client:         newUpstreamClient(),
			url:            upstreamServer.URL + "/",
			attemptTimeout: options.attemptTimeout,
			maxAttempts:    3,
			backoff:        time.Millisecond,
			maxBytes:       1 << 20,
			metrics:        testMetrics,
			logger:         logger,
		},
		metrics:        testMetrics,
		logger:         logger,
		requestTimeout: options.requestTimeout,
	}
	if options.maxInFlight > 0 {
		service.slots = make(chan struct{}, options.maxInFlight)
	}
	service.ready.Store(true)

	serviceServer := httptest.NewServer(service.routes())
	t.Cleanup(serviceServer.Close)
	return service, serviceServer
}

// sequence serves the given bodies in order, repeating the last one. A nil body means 500.
func sequence(calls *atomic.Int32, bodies ...[]byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		callIndex := int(calls.Add(1)) - 1
		body := bodies[min(callIndex, len(bodies)-1)]
		if body == nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func get(t *testing.T, url string) (*http.Response, []byte) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, body
}

func TestDocumentServesValidFilesWithCorrectType(t *testing.T) {
	for _, testCase := range []struct{ file, wantType string }{
		{"dummy.png", "image/png"},
		{"dummy.pdf", "application/pdf"},
	} {
		t.Run(testCase.file, func(t *testing.T) {
			wantBody := mustRead(t, testCase.file)
			var calls atomic.Int32
			_, serviceServer := newTestService(t, testOptions{}, sequence(&calls, wantBody))

			response, body := get(t, serviceServer.URL+"/529852")

			if response.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", response.StatusCode)
			}
			if contentType := response.Header.Get("Content-Type"); contentType != testCase.wantType {
				t.Errorf("Content-Type = %q, want %q", contentType, testCase.wantType)
			}
			if !bytes.Equal(body, wantBody) {
				t.Error("body differs from upstream document")
			}
		})
	}
}

func TestDocumentRetriesCorruptUpstreamResponse(t *testing.T) {
	var calls atomic.Int32
	_, serviceServer := newTestService(t, testOptions{},
		sequence(&calls, mustRead(t, "corrupt-dummy.pdf"), nil, mustRead(t, "dummy.pdf")))

	response, _ := get(t, serviceServer.URL+"/1")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if attempts := response.Header.Get("X-Upstream-Attempts"); attempts != "3" {
		t.Errorf("X-Upstream-Attempts = %s, want 3", attempts)
	}
}

func TestDocumentFailsSafeWhenUpstreamNeverValid(t *testing.T) {
	for name, upstreamBody := range map[string][]byte{
		"always corrupt": mustRead(t, "corrupt-dummy.pdf"),
		"always 500":     nil,
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			_, serviceServer := newTestService(t, testOptions{}, sequence(&calls, upstreamBody))

			response, body := get(t, serviceServer.URL+"/1")

			if response.StatusCode != http.StatusBadGateway {
				t.Fatalf("status = %d, want 502", response.StatusCode)
			}
			if contentType := response.Header.Get("Content-Type"); contentType != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", contentType)
			}
			if bytes.Contains(body, []byte("%PDF")) {
				t.Error("corrupt document leaked to the client")
			}
			if callCount := calls.Load(); callCount != 3 {
				t.Errorf("upstream calls = %d, want 3", callCount)
			}
		})
	}
}

func TestDocumentTimesOutSlowUpstream(t *testing.T) {
	neverResponds := func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	_, serviceServer := newTestService(t,
		testOptions{attemptTimeout: 20 * time.Millisecond, requestTimeout: 200 * time.Millisecond},
		neverResponds)

	start := time.Now()
	response, _ := get(t, serviceServer.URL+"/1")

	if response.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", response.StatusCode)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("request took %s, want it bounded by the request timeout", elapsed)
	}
}

func TestDocumentRejectsInvalidIDs(t *testing.T) {
	var calls atomic.Int32
	_, serviceServer := newTestService(t, testOptions{}, sequence(&calls, mustRead(t, "dummy.png")))

	for _, path := range []string{"/abc", "/-1", "/1.5", "/123456789012345678901"} {
		response, _ := get(t, serviceServer.URL+path)
		if response.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", path, response.StatusCode)
		}
	}
	for _, path := range []string{"/", "/1/2"} {
		response, _ := get(t, serviceServer.URL+path)
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", path, response.StatusCode)
		}
	}
	if callCount := calls.Load(); callCount != 0 {
		t.Errorf("upstream called %d times for invalid requests, want 0", callCount)
	}
}

func TestDocumentShedsLoadAtCapacity(t *testing.T) {
	upstreamEntered := make(chan struct{})
	releaseUpstream := make(chan struct{})
	pngBytes := mustRead(t, "dummy.png")
	blockingUpstream := func(w http.ResponseWriter, r *http.Request) {
		upstreamEntered <- struct{}{}
		<-releaseUpstream
		_, _ = w.Write(pngBytes)
	}
	_, serviceServer := newTestService(t, testOptions{maxInFlight: 1}, blockingUpstream)

	firstStatus := make(chan int, 1)
	go func() {
		response, err := http.Get(serviceServer.URL + "/1")
		if err != nil {
			firstStatus <- 0
			return
		}
		response.Body.Close()
		firstStatus <- response.StatusCode
	}()
	<-upstreamEntered

	response, _ := get(t, serviceServer.URL+"/2")
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("second request status = %d, want 503", response.StatusCode)
	}
	if response.Header.Get("Retry-After") == "" {
		t.Error("missing Retry-After header on shed request")
	}

	close(releaseUpstream)
	if status := <-firstStatus; status != http.StatusOK {
		t.Errorf("first request status = %d, want 200", status)
	}
}

func TestProbes(t *testing.T) {
	var calls atomic.Int32
	service, serviceServer := newTestService(t, testOptions{}, sequence(&calls, nil))

	for _, path := range []string{"/healthz", "/readyz"} {
		if response, _ := get(t, serviceServer.URL+path); response.StatusCode != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", path, response.StatusCode)
		}
	}

	service.ready.Store(false)
	if response, _ := get(t, serviceServer.URL+"/readyz"); response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("/readyz while draining: status = %d, want 503", response.StatusCode)
	}
	if response, _ := get(t, serviceServer.URL+"/healthz"); response.StatusCode != http.StatusOK {
		t.Errorf("/healthz while draining: status = %d, want 200", response.StatusCode)
	}
	if callCount := calls.Load(); callCount != 0 {
		t.Errorf("probes called upstream %d times, want 0", callCount)
	}
}

func TestMetricsUseRoutePatternNotRawPath(t *testing.T) {
	var calls atomic.Int32
	service, serviceServer := newTestService(t, testOptions{}, sequence(&calls, mustRead(t, "dummy.png")))
	get(t, serviceServer.URL+"/1")
	get(t, serviceServer.URL+"/2")

	recorder := httptest.NewRecorder()
	promhttp.HandlerFor(service.metrics.registry, promhttp.HandlerOpts{}).
		ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	metricsOutput := recorder.Body.String()

	for _, wantLine := range []string{
		`document_service_http_requests_total{code="200",route="GET /{id}"} 2`,
		`document_service_upstream_attempts_total{result="ok"} 2`,
		`document_service_documents_served_total{content_type="image/png"} 2`,
	} {
		if !strings.Contains(metricsOutput, wantLine) {
			t.Errorf("metrics output missing %q", wantLine)
		}
	}
}
