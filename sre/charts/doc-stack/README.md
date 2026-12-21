# doc-stack Helm chart

Deploys the complete document-service stack into one namespace:

| Component | Workload | Service | Port |
| --- | --- | --- | ---: |
| Dummy document provider | Deployment | `dummy-service` | 3000 |
| Document service | Deployment | `doc-service` | 8080 |
| Prometheus | Deployment + PVC | `prometheus` | 9090 |
| Grafana | Deployment + PVC | `grafana` | 3000 |

All Services are `ClusterIP`, so components reach each other through Kubernetes DNS:

```text
http://dummy-service:3000
http://doc-service:8080/metrics
http://prometheus:9090
http://grafana:3000
```

Fully qualified names use `<service>.<namespace>.svc.cluster.local`.

The chart intentionally does **not** template the Namespace or the Grafana credentials. Create both before installing.

## Requirements

- Helm 3.12+ or Helm 4
- A reachable cluster and a `kubectl` context pointing at it
- Container images available to that cluster (loaded locally for kind, or pulled from a container registry for a remote cluster)

## Values files

| File | Purpose |
| --- | --- |
| `values.yaml` | Defaults shared by every environment |
| `values-kind.yaml` | Local kind cluster: local image names, `IfNotPresent` pull policy, default StorageClass |

Override images, replicas, storage, and resources through your own values file when targeting a different cluster. Do not commit environment-specific secrets.

## Build and load local images (kind)

From the `sre` directory:

```sh
docker build -t dummy-service ./dummy-pdf-or-png
docker build -t doc-service ./doc-service
docker build -t doc-prometheus ./prometheus
docker build -t doc-grafana ./grafana

kind create cluster --name doc-service --wait 120s

kind load docker-image --name doc-service \
  dummy-service:latest doc-service:latest \
  doc-prometheus:latest doc-grafana:latest
```

## Create the Grafana Secret

Credentials are read from an existing Secret so they never live in the chart or in git. The keys are configurable through `grafana.admin.userKey` and `grafana.admin.passwordKey`.

```sh
kubectl create namespace doc-system --dry-run=client -o yaml | kubectl apply -f -

kubectl -n doc-system create secret generic grafana-admin \
  --from-literal=admin-user=admin \
  --from-literal=admin-password='replace-with-a-secure-password' \
  --dry-run=client -o yaml | kubectl apply -f -
```

## Install

```sh
helm upgrade --install doc-stack ./charts/doc-stack \
  --namespace doc-system \
  --create-namespace \
  -f ./charts/doc-stack/values-kind.yaml \
  --wait --timeout 5m
```

`upgrade --install` is idempotent: it installs on the first run and upgrades afterwards.

## Access

ClusterIP Services are internal. Forward them for local access, each in its own terminal:

```sh
kubectl -n doc-system port-forward svc/doc-service 8080:8080
kubectl -n doc-system port-forward svc/prometheus 9090:9090
kubectl -n doc-system port-forward svc/grafana 3001:3000
```

Then open:

- Document service: http://localhost:8080
- Prometheus: http://localhost:9090
- Grafana: http://localhost:3001
- Dashboard: http://localhost:3001/d/doc-service-overview/doc-service-overview

Generate traffic so Prometheus has something to scrape:

```sh
for id in 1 2 3 4 5; do
  curl -o /dev/null "http://localhost:8080/$id"
done
```

## Verify

```sh
helm -n doc-system status doc-stack
helm -n doc-system list
kubectl -n doc-system get deployments,pods,services,pvc
kubectl -n doc-system rollout status deployment/doc-service
```

Check internal DNS with a throwaway pod:

```sh
kubectl -n doc-system run dns-check --rm -it \
  --image=busybox:1.37 --restart=Never -- \
  nslookup doc-service
```

## Upgrade

Edit `values.yaml` or your environment values file, then rerun the same install command. Helm records each change as a revision.

Prometheus and Grafana pods carry checksum annotations derived from their ConfigMaps, so changing scrape configuration, datasources, or dashboards rolls the affected pods automatically.

After rebuilding an image with the same tag (for example `doc-service:latest`), force a rollout:

```sh
kubectl -n doc-system rollout restart deployment/doc-service
```

Prefer immutable versioned tags for anything beyond local development.

## Rollback

```sh
helm -n doc-system history doc-stack
helm -n doc-system rollback doc-stack <revision>
```

Rollback reverts chart-managed resources. It does not restore data written to a PersistentVolumeClaim.

## Uninstall

```sh
helm -n doc-system uninstall doc-stack
```

This removes chart-managed Deployments, Services, and ConfigMaps. Both PersistentVolumeClaims carry `helm.sh/resource-policy: keep`, so Helm intentionally leaves them in place to protect your data. Delete them explicitly when you no longer need the data:

```sh
kubectl -n doc-system delete pvc prometheus-data grafana-data
```

The `grafana-admin` Secret and the namespace are also left behind. Remove them separately:

```sh
kubectl -n doc-system delete secret grafana-admin --ignore-not-found
kubectl delete namespace doc-system
```

## Adopting existing resources

If the stack was previously deployed with `kubectl apply -k ./k8s`, Helm refuses to take over objects it does not own. To migrate without deleting PVC data:

```sh
resources=(
  deployment/doc-service deployment/dummy-service deployment/prometheus deployment/grafana
  service/doc-service service/dummy-service service/prometheus service/grafana
  configmap/grafana-dashboard-provider configmap/grafana-dashboards configmap/grafana-datasource configmap/prometheus-config
  persistentvolumeclaim/grafana-data persistentvolumeclaim/prometheus-data
)

for resource in "${resources[@]}"; do
  kubectl -n doc-system annotate "$resource" \
    meta.helm.sh/release-name=doc-stack \
    meta.helm.sh/release-namespace=doc-system --overwrite
  kubectl -n doc-system label "$resource" \
    app.kubernetes.io/managed-by=Helm --overwrite
done

helm upgrade --install doc-stack ./charts/doc-stack \
  --namespace doc-system \
  -f ./charts/doc-stack/values-kind.yaml \
  --server-side=false \
  --wait --timeout 5m
```

Client-side apply (`--server-side=false`) avoids field-manager conflicts with objects previously written by `kubectl apply`. If Helm still reports a conflict, add `--force-conflicts` with server-side apply, or `--take-ownership` when only the Helm ownership metadata is missing.

Once Helm owns a resource, do not also apply it with Kustomize. One owner per resource.

## Chart layout

```text
charts/doc-stack/
├── Chart.yaml
├── values.yaml
├── values-kind.yaml
├── dashboards/
│   └── doc-service.json
└── templates/
    ├── _helpers.tpl
    ├── NOTES.txt
    ├── dummy-deployment.yaml
    ├── dummy-service.yaml
    ├── doc-deployment.yaml
    ├── doc-service.yaml
    ├── prometheus-configmap.yaml
    ├── prometheus-deployment.yaml
    ├── prometheus-pvc.yaml
    ├── prometheus-service.yaml
    ├── grafana-datasource-configmap.yaml
    ├── grafana-dashboard-provider-configmap.yaml
    ├── grafana-dashboards-configmap.yaml
    ├── grafana-deployment.yaml
    ├── grafana-pvc.yaml
    └── grafana-service.yaml
```

## Validate changes

```sh
helm lint ./charts/doc-stack -f ./charts/doc-stack/values-kind.yaml

helm template doc-stack ./charts/doc-stack \
  --namespace doc-system \
  -f ./charts/doc-stack/values-kind.yaml \
  | kubeconform -strict -summary -
```
