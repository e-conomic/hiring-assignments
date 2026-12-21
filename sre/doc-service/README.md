# doc-service

Node.js service that retrieves a document from `dummy-pdf-or-png`, preserves its PDF or PNG MIME type, and exposes a health endpoint.

## Endpoints

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/:id` | Forward a numeric document ID (1–20 digits) and stream back the document. |
| `GET` | `/health` | Liveness check; returns `{"status":"ok"}`. This does not depend on upstream availability. |

The document endpoint returns `400` for an invalid ID, `404` when the upstream document is not found, `502` for upstream/network/protocol failures, and `504` when the upstream deadline expires. Error responses are JSON and successful document responses are streamed rather than buffered in memory.

Every response includes an `X-Request-Id` header, and requests are logged as structured JSON.

## Run locally

Requires Node.js 20 or newer.

1. Start the provided upstream service in another terminal:

   ```sh
   cd ../dummy-pdf-or-png
   make build run
   ```

2. Install and start this service:

   ```sh
   npm ci
   npm start
   ```

3. Try the endpoints:

   ```sh
   curl --output document http://localhost:8080/529852
   curl http://localhost:8080/health
   ```

The upstream is randomly a PDF, PNG, or intentionally corrupt PDF, so use the returned `Content-Type` to choose the appropriate filename extension. A corrupt PDF is still returned as `application/pdf`; this service does not alter document contents.

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listening port. |
| `DOCUMENT_SERVICE_URL` | `http://localhost:3000` | Base URL of the upstream document service. |
| `UPSTREAM_TIMEOUT_MS` | `5000` | Deadline for receiving and streaming the upstream response. |
| `LOG_LEVEL` | `info` | Pino log level. |
| `SHUTDOWN_TIMEOUT_MS` | `10000` | Maximum graceful shutdown wait. |

See `.env.example` for a template. The application does not automatically load `.env` files.

## Test

```sh
npm test
```

The tests use Node's built-in test runner and cover documents, MIME types, validation, health, upstream errors, and timeouts.

## Docker

Build the image:

```sh
docker build -t doc-service .
```

Run both services on a shared container network:

```sh
docker build -t dummy-pdf-or-png ../dummy-pdf-or-png
docker network create document-network
docker run -d --name dummy-documents --network document-network dummy-pdf-or-png
docker run --rm -p 8080:8080 --network document-network \
  -e DOCUMENT_SERVICE_URL=http://dummy-documents:3000 \
  doc-service
```

On macOS or Windows, you can instead run the upstream on the host and set `DOCUMENT_SERVICE_URL=http://host.docker.internal:3000`.

The image runs as the unprivileged `node` user, includes a health check, and handles `SIGTERM`/`SIGINT` for graceful shutdown.

## Observability

For Dockerfile-only Prometheus and Grafana setup instructions, see [`../OBSERVABILITY.md`](../OBSERVABILITY.md). No Docker Compose configuration is required.

For Kubernetes deployment with Helm, including ClusterIP Services, ConfigMaps, persistent storage, and local access instructions, see [`../charts/doc-stack/README.md`](../charts/doc-stack/README.md). The previous Kustomize manifests in [`../k8s`](../k8s) are superseded by the chart.
