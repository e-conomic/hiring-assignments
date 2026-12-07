# Running document-service locally

All commands run from the `sre/` folder.

## Requirements

- Docker (with Compose)
- Go 1.27+ (unit tests only)
- Python 3 (load test only)

## Unit tests

```bash
make test
```

## Start the stack

```bash
make up      # builds and starts dummy, document-service, Prometheus and Grafana
make smoke   # 50 requests, fails on any non-200 or unexpected content type
```

| What | URL |
|---|---|
| Service | http://localhost:8080/42 |
| Health | http://localhost:8080/healthz, http://localhost:8080/readyz |
| Prometheus | http://localhost:9090/targets |
| Grafana dashboard | http://localhost:3000 |

Logs:

```bash
docker compose logs -f document-service
```

Stop everything:

```bash
make down
```

## Load test

The first run creates a virtualenv in `loadtest/.venv` and installs Locust.

```bash
make load      # headless, about 5 minutes
make load-ui   # interactive, http://localhost:8089
```

The default profile adds 50 users every 30 seconds up to 500. Each response is checked
for status 200 and a body that matches its Content-Type. Results are written to
`loadtest/results/<timestamp>/` (`report.html` and CSV files).

To change the profile with environment variables:

```bash
STEP_USERS=25 STEP_SECONDS=60 MAX_USERS=300 make load
```

To watch the Grafana dashboard while the test runs: request rate, p50/p95/p99 latency,
error ratio, in-flight requests and upstream attempts (including corrupt files caught).

### Without load shedding

The service returns 503 once 200 requests are in flight. To find the raw limit instead:

```bash
MAX_IN_FLIGHT=0 make up
make load
```

