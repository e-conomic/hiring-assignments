# Observability stack

> **Kubernetes deployments use Helm.** The chart at [`charts/doc-stack`](charts/doc-stack) is the primary deployment path. See [`charts/doc-stack/README.md`](charts/doc-stack/README.md) for install, upgrade, rollback, and uninstall instructions.
>
> The Docker instructions below remain valid for running the stack without Kubernetes. The previous Kustomize manifests in [`k8s`](k8s) are superseded by the chart and kept only for reference.

## Dockerfile-based stack

This setup runs the document service, dummy upstream, Prometheus, and Grafana as individual Docker containers. It does not use Docker Compose.

Prometheus scrapes `doc_service:8080/metrics`. Grafana uses `http://prometheus:9090` as its Prometheus datasource and loads the **Doc Service Overview** dashboard automatically.

## Build the images

Run these commands from this `sre` directory:

```sh
docker build -t dummy-service ./dummy-pdf-or-png
docker build -t doc-service ./doc-service
docker build -t doc-prometheus ./prometheus
docker build -t doc-grafana ./grafana
```

## Create the network and persistent volumes

```sh
docker network create document-network
docker volume create prometheus-data
docker volume create grafana-data
```

If a resource already exists, skip its creation command.

## Run the application services

```sh
docker run -d \
  --name dummy_service \
  --network document-network \
  dummy-service

docker run -d \
  --name doc_service \
  --network document-network \
  -p 8080:8080 \
  -e DOCUMENT_SERVICE_URL=http://dummy_service:3000 \
  doc-service
```

The dummy service does not need a host port mapping. `doc_service` reaches it through the shared network on port `3000`.

## Run Prometheus

```sh
docker run -d \
  --name prometheus \
  --network document-network \
  -p 9090:9090 \
  -v prometheus-data:/prometheus \
  doc-prometheus
```

Prometheus is available at http://localhost:9090. Its scrape configuration is baked into the image from `prometheus/prometheus.yml`.

## Run Grafana

```sh
docker run -d \
  --name grafana \
  --network document-network \
  -p 3001:3000 \
  -e GF_SECURITY_ADMIN_USER=admin \
  -e GF_SECURITY_ADMIN_PASSWORD=admin \
  -v grafana-data:/var/lib/grafana \
  doc-grafana
```

Open http://localhost:3001 and sign in with `admin` / `admin`. The dashboard is available directly at:

http://localhost:3001/d/doc-service-overview/doc-service-overview

Generate traffic to populate the graphs:

```sh
for id in 1 2 3 4 5; do
  curl -o /dev/null "http://localhost:8080/$id"
done
```

Prometheus scrapes new metrics every 15 seconds.

## Stop and remove the containers

```sh
docker rm -f grafana prometheus doc_service dummy_service
```

The named volumes retain Prometheus and Grafana data. Remove them explicitly if you no longer need that data:

```sh
docker volume rm prometheus-data grafana-data
```

## Path to Kubernetes

Dockerfiles only package the applications and their default configuration. Networking and runtime credentials stay outside the images, which maps cleanly to Kubernetes:

- Each container becomes a Deployment and Service.
- `doc_service`, `dummy_service`, and `prometheus` DNS names can be reused by Kubernetes Services.
- Prometheus and Grafana provisioning files can move to ConfigMaps.
- Grafana credentials should come from a Kubernetes Secret rather than command-line environment variables.
- The named Docker volumes correspond to PersistentVolumeClaims.
- HTTP health endpoints can be used for Kubernetes probes.

Change the default Grafana credentials before using this setup outside local development.

## Kubernetes with Helm

The `charts/doc-stack` chart packages the same four components as Deployments, ClusterIP Services, ConfigMaps, Secrets, and PersistentVolumeClaims. It keeps the Docker images unchanged and adds environment-specific configuration through values files:

- `values-kind.yaml` for local development on kind.
- `values.yaml` defaults shared by every environment.

Local deployment from the `sre` directory:

```sh
helm upgrade --install doc-stack ./charts/doc-stack \
  --namespace doc-system \
  --create-namespace \
  -f ./charts/doc-stack/values-kind.yaml \
  --wait --timeout 5m
```

Prometheus and Grafana pods include ConfigMap checksum annotations, so changing scrape configuration, datasources, or dashboards triggers a rollout without a manual restart.

For the full lifecycle, including Grafana Secret creation, rollback, and uninstall, see [`charts/doc-stack/README.md`](charts/doc-stack/README.md).
